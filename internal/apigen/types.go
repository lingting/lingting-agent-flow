package apigen

import (
	"fmt"
	"go/types"
	"reflect"
	"strings"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// domainPackage 是被展开的内嵌领域包。
const domainPackage = "github.com/lingting/agentflow/internal/domain"

// typeKey 是类型图的稳定键。
type typeKey struct {
	pkg  string
	name string
}

// typeRef 返回类型的 IR 引用，并把结构体展开进类型图。
//
// 无法准确映射的类型（any、函数、匿名结构体、通道、接口）一律返回错误：生成器宁可
// 失败并指名类型，也不产出 unknown / any 这类静默退化的契约。
func (b *builder) typeRef(target types.Type) (apikit.TypeRef, error) {
	switch typed := target.(type) {
	case *types.Pointer:
		elem, err := b.typeRef(typed.Elem())
		if err != nil {
			return apikit.TypeRef{}, err
		}
		elem.Pointer = true
		return elem, nil
	case *types.Slice:
		elem, err := b.typeRef(typed.Elem())
		if err != nil {
			return apikit.TypeRef{}, err
		}
		return apikit.TypeRef{Kind: apikit.KindSlice, Elem: &elem}, nil
	case *types.Map:
		if !isStringKind(typed.Key()) {
			return apikit.TypeRef{}, fmt.Errorf("Map 只支持字符串键，当前是 %s", types.TypeString(typed.Key(), nil))
		}
		elem, err := b.typeRef(typed.Elem())
		if err != nil {
			return apikit.TypeRef{}, err
		}
		return apikit.TypeRef{Kind: apikit.KindMap, Elem: &elem}, nil
	case *types.Named:
		return b.namedTypeRef(typed)
	case *types.Basic:
		return apikit.TypeRef{Kind: apikit.KindScalar, Name: typed.Name()}, nil
	default:
		return apikit.TypeRef{}, fmt.Errorf("类型 %s 无法映射", types.TypeString(target, nil))
	}
}

// namedTypeRef 返回具名类型的 IR 引用。
func (b *builder) namedTypeRef(named *types.Named) (apikit.TypeRef, error) {
	object := named.Obj()
	packagePath := objectPackagePath(object)
	if packagePath == "time" && object.Name() == "Time" {
		return apikit.TypeRef{Kind: apikit.KindTime, Package: packagePath, Name: object.Name()}, nil
	}
	switch underlying := named.Underlying().(type) {
	case *types.Basic:
		// 字符串别名与枚举按底层字符串处理，不生成品牌类型。
		return apikit.TypeRef{Kind: apikit.KindNamed, Package: packagePath, Name: object.Name()}, nil
	case *types.Struct:
		if err := b.collectType(named); err != nil {
			return apikit.TypeRef{}, err
		}
		return apikit.TypeRef{Kind: apikit.KindStruct, Package: packagePath, Name: object.Name()}, nil
	case *types.Slice, *types.Map, *types.Pointer:
		return b.typeRef(underlying)
	case *types.Interface:
		return apikit.TypeRef{}, fmt.Errorf("类型 %s 是接口，无法映射", object.Name())
	default:
		return apikit.TypeRef{}, fmt.Errorf("类型 %s 无法映射", object.Name())
	}
}

// collectType 把具名结构体展开进类型图。
//
// 先占位再展开：递归类型（例如树形结构）不会导致无限递归，引用保持为类型引用。
func (b *builder) collectType(named *types.Named) error {
	object := named.Obj()
	key := typeKey{pkg: objectPackagePath(object), name: object.Name()}
	if _, ok := b.types[key]; ok {
		return nil
	}
	b.types[key] = apikit.Type{Package: key.pkg, Name: key.name}
	structType, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	fields := make([]apikit.Field, 0, structType.NumFields())
	for index := 0; index < structType.NumFields(); index++ {
		variable := structType.Field(index)
		jsonName, options, ok := jsonField(structType.Tag(index))
		if !ok {
			continue
		}
		if _, err := b.typeRef(variable.Type()); err != nil {
			return fmt.Errorf("字段 %s.%s: %w", object.Name(), variable.Name(), err)
		}
		field := apikit.Field{
			Name:     variable.Name(),
			JSONName: jsonName,
			GoType:   goTypeText(variable.Type()),
			Options:  options,
			Pointer:  isPointer(variable.Type()),
			Optional: optionalField(variable.Type(), options),
			Embedded: isDomainType(variable.Type()),
		}
		b.noteOmitemptyWarning(key, field, variable.Type())
		fields = append(fields, field)
	}
	b.types[key] = apikit.Type{Package: key.pkg, Name: key.name, Fields: fields}
	return nil
}

// fieldsOf 返回已展开类型的字段列表。
func (b *builder) fieldsOf(target types.Type) ([]apikit.Field, bool) {
	named, ok := target.(*types.Named)
	if !ok {
		return nil, false
	}
	key := typeKey{pkg: objectPackagePath(named.Obj()), name: named.Obj().Name()}
	collected, ok := b.types[key]
	if !ok {
		return nil, false
	}
	return collected.Fields, true
}

// noteOmitemptyWarning 记录"omitempty 不会生效"的字段。
//
// encoding/json 不省略零值结构体，因此 time.Time 一类的非指针字段即使写了 omitempty
// 也总是出现在响应里：这类字段在 IR 中记为必填，并留下一条告警。
func (b *builder) noteOmitemptyWarning(key typeKey, field apikit.Field, target types.Type) {
	if !strings.Contains(field.Options, "omitempty") || field.Pointer || zeroOmittable(target) {
		return
	}
	b.warnings = append(b.warnings, fmt.Sprintf(
		"%s.%s 是 %s 且带 omitempty：encoding/json 不会省略零值，IR 记为必填",
		key.name, field.Name, field.GoType,
	))
}

// objectPackagePath 返回对象所在包路径，内置类型的包路径为空。
func objectPackagePath(object *types.TypeName) string {
	if object.Pkg() == nil {
		return ""
	}
	return object.Pkg().Path()
}

// goTypeText 返回类型的 Go 源码形式（包名限定，不含完整路径）。
//
// IR 里保存这种形式而不是 go/types 对象：Builder 只消费字符串，跨机器生成结果一致。
func goTypeText(target types.Type) string {
	return types.TypeString(target, func(pkg *types.Package) string {
		return pkg.Name()
	})
}

// jsonField 解析结构体字段的 JSON 契约。
//
// 没有 json 标签的字段不属于对外契约；json:"-" 表示显式排除。
func jsonField(tag string) (string, string, bool) {
	value, ok := reflect.StructTag(tag).Lookup("json")
	if !ok {
		return "", "", false
	}
	parts := strings.Split(value, ",")
	name := strings.TrimSpace(parts[0])
	if name == "-" {
		return "", "", false
	}
	return name, strings.Join(parts[1:], ","), true
}

// isPointer 判断类型是否为指针。
func isPointer(target types.Type) bool {
	_, ok := target.(*types.Pointer)
	return ok
}

// optionalField 判断字段在 JSON 中是否可以被省略。
func optionalField(target types.Type, options string) bool {
	if !strings.Contains(options, "omitempty") {
		return false
	}
	if isPointer(target) {
		return true
	}
	return zeroOmittable(target)
}

// zeroOmittable 判断零值是否会被 encoding/json 的 omitempty 省略。
//
// 基础标量、切片、映射、通道、接口与指针的零值会被省略；结构体与数组不会——这正是
// time.Time + omitempty 这类字段必须记为必填的原因。
func zeroOmittable(target types.Type) bool {
	switch target.Underlying().(type) {
	case *types.Basic, *types.Slice, *types.Map, *types.Chan, *types.Interface, *types.Pointer:
		return true
	default:
		return false
	}
}

// isDomainType 判断类型是否来自领域包。
func isDomainType(target types.Type) bool {
	named, ok := target.(*types.Named)
	if !ok {
		return false
	}
	return objectPackagePath(named.Obj()) == domainPackage
}
