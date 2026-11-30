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
	// json.RawMessage 是 []byte 的具名类型，它在 Go 侧不表达内部结构。
	//
	// 这类字段必须由 APITypeOverrides 显式指向真实类型：静默退化成 unknown / any 会让
	// 调用方失去类型信息，也掩盖了"接口契约没有被表达"这一事实。
	if packagePath == "encoding/json" && object.Name() == "RawMessage" {
		return apikit.TypeRef{}, fmt.Errorf("类型 json.RawMessage 需要在 APITypeOverrides 中声明真实类型")
	}
	switch underlying := named.Underlying().(type) {
	case *types.Basic:
		// 字符串别名与枚举按底层字符串处理，不生成品牌类型。
		//
		// 数值与布尔别名不在此列：TypeScript 侧无法区分"字符串枚举"与"数值枚举"，把
		// int64 别名映射成 number 会掩盖"这其实是另一个类型"的事实，因此显式失败。
		if underlying.Info()&types.IsString == 0 {
			return apikit.TypeRef{}, fmt.Errorf("类型 %s 不是字符串型别名，无法映射", object.Name())
		}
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
	fields, err := b.structFields(object.Name(), structType)
	if err != nil {
		return fmt.Errorf("类型 %s: %w", object.Name(), err)
	}
	b.types[key] = apikit.Type{Package: key.pkg, Name: key.name, Fields: fields}
	return nil
}

// fieldSource 是一个字段的取值来源与标签名。
type fieldSource struct {
	// tag 是标签名：json、query 或 header。
	tag string
	// name 是该来源下的对外字段名。
	name string
	// options 是标签中的选项原文。
	options string
}

// structFields 按来源标签展开结构体的对外字段。
//
// 请求体按 json 标签，查询参数与请求头按 query / header 标签：同一个结构在不同参数来源下
// 的对外字段集合不同，只读 json 标签会让 Query[T] 的字段完全丢失。
func (b *builder) structFields(owner string, structType *types.Struct) ([]apikit.Field, error) {
	fields := make([]apikit.Field, 0, structType.NumFields())
	for index := 0; index < structType.NumFields(); index++ {
		variable := structType.Field(index)
		source, ok := fieldSourceOf(structType.Tag(index))
		if !ok {
			continue
		}
		ref, err := b.fieldTypeRef(owner, variable)
		if err != nil {
			return nil, fmt.Errorf("字段 %s: %w", variable.Name(), err)
		}
		field := apikit.Field{
			Name:     variable.Name(),
			JSONName: source.name,
			GoType:   goTypeText(variable.Type()),
			Type:     ref,
			Options:  source.options,
			Source:   source.tag,
			Pointer:  isPointer(variable.Type()),
			Optional: optionalField(variable.Type(), source.options),
			Embedded: isDomainType(variable.Type()),
		}
		b.noteOmitemptyWarning(owner, variable, field)
		fields = append(fields, field)
	}
	return fields, nil
}

// fieldSourceOf 返回字段的取值来源；没有对外标签或显式排除时返回 false。
//
// 优先级固定为 json、query、header：请求体字段不写 query / header 标签，查询参数与请求头
// 字段不写 json 标签，三者不会同时出现。
func fieldSourceOf(tag string) (fieldSource, bool) {
	for _, name := range fieldTagOrder {
		value, ok := reflect.StructTag(tag).Lookup(name)
		if !ok {
			continue
		}
		parsed, ok := parseFieldTag(value)
		if !ok {
			return fieldSource{}, false
		}
		parsed.tag = name
		return parsed, true
	}
	return fieldSource{}, false
}

// fieldTagOrder 是字段标签的识别顺序。
var fieldTagOrder = []string{"json", "query", "header"}

// parseFieldTag 解析一个字段标签值。
//
// 空名与 "-" 表示不参与对外契约；选项按逗号切分后原样保留。
func parseFieldTag(value string) (fieldSource, bool) {
	parts := strings.Split(value, ",")
	name := strings.TrimSpace(parts[0])
	if name == "-" {
		return fieldSource{}, false
	}
	return fieldSource{name: name, options: strings.Join(parts[1:], ",")}, true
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
func (b *builder) noteOmitemptyWarning(owner string, variable *types.Var, field apikit.Field) {
	if !strings.Contains(field.Options, "omitempty") || field.Pointer || zeroOmittable(variable.Type()) {
		return
	}
	b.warnings = append(b.warnings, fmt.Sprintf(
		"%s.%s 是 %s 且带 omitempty：encoding/json 不会省略零值，IR 记为必填",
		owner, field.Name, field.GoType,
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
