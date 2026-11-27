package apikit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
)

// 参数来源的结构体标签名。
const (
	// queryTag 标记查询参数结构体字段，例如 `query:"current"`。
	queryTag = "query"
	// headerTag 标记请求头结构体字段，例如 `header:"Last-Event-ID"`。
	headerTag = "header"
)

// Path 是路径参数。
//
// 参数名必须与路由模板中的 {name} 完全一致，取值由运行时去掉首尾空白后交给 Handler；
// 空白或含 / 的取值在进入 Handler 之前就按接口不存在（404）处理。
type Path[T any] struct {
	value T
}

// Value 返回路径参数取值。
func (p Path[T]) Value() T {
	return p.value
}

// StringPath 构造字符串路径参数。
//
// 现有 14 个路径参数全部是字符串标识；非字符串类型的路径参数需要先决定类型映射，
// 生成器会拒绝生成，不在运行期做反射猜测。
func StringPath(raw string) Path[string] {
	return Path[string]{value: raw}
}

// Query 是查询参数。
//
// T 是带 query 标签的结构体；字段缺失取零值，取值非法按 400 invalid_request 拒绝。
// 字段默认值不属于适配层：需要默认值的接口在 Handler 内显式处理。
type Query[T any] struct {
	value T
}

// Value 返回查询参数结构。
func (q Query[T]) Value() T {
	return q.value
}

// ParseQuery 解析查询参数。
func ParseQuery[T any](values url.Values) (Query[T], error) {
	value, err := bindTagged[T](querySource(values), queryTag)
	if err != nil {
		return Query[T]{}, err
	}
	return Query[T]{value: value}, nil
}

// Header 是请求头参数。
//
// T 是带 header 标签的结构体；标签名按 http.Header 的规范键读取（大小写不敏感）。
type Header[T any] struct {
	value T
}

// Value 返回请求头结构。
func (h Header[T]) Value() T {
	return h.value
}

// ParseHeader 解析请求头参数。
func ParseHeader[T any](header http.Header) (Header[T], error) {
	value, err := bindTagged[T](headerSource(header), headerTag)
	if err != nil {
		return Header[T]{}, err
	}
	return Header[T]{value: value}, nil
}

// Cookie 是 Cookie 参数。
//
// 当前接口没有 Cookie 输入，本小节只定义契约：解析运行时随第一个使用 Cookie 的接口
// 一起接入，避免留下没有调用方的解析代码。
type Cookie[T any] struct {
	value T
}

// Value 返回 Cookie 结构。
func (c Cookie[T]) Value() T {
	return c.value
}

// Body 是必填 JSON 请求体。
//
// 空体、非 JSON、未知字段与多个对象一律按 400 invalid_request 拒绝；请求体不设大小上限
// （D2 已裁决移除全部大小上限）。
type Body[T any] struct {
	value T
}

// Value 返回请求体结构。
func (b Body[T]) Value() T {
	return b.value
}

// ParseBody 解析必填 JSON 请求体。
func ParseBody[T any](reader io.Reader) (Body[T], error) {
	value, err := decodeJSONBody[T](reader, false)
	if err != nil {
		return Body[T]{}, err
	}
	return Body[T]{value: value}, nil
}

// OptionalBody 是可选 JSON 请求体。
//
// 空体等价于零值（等价于"本次不提交任何字段"），其余校验与 Body 相同。
type OptionalBody[T any] struct {
	value T
}

// Value 返回请求体结构。
func (b OptionalBody[T]) Value() T {
	return b.value
}

// ParseOptionalBody 解析可选 JSON 请求体。
func ParseOptionalBody[T any](reader io.Reader) (OptionalBody[T], error) {
	value, err := decodeJSONBody[T](reader, true)
	if err != nil {
		return OptionalBody[T]{}, err
	}
	return OptionalBody[T]{value: value}, nil
}

// decodeJSONBody 解析单个 JSON 对象。
//
// optional 为 true 时空体返回零值，否则按"请求体不能为空"拒绝。
func decodeJSONBody[T any](reader io.Reader, optional bool) (T, error) {
	var value T
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		if errors.Is(err, io.EOF) {
			if optional {
				return value, nil
			}
			return value, invalidRequest("请求体不能为空")
		}
		return value, invalidRequest("请求体不是合法的 JSON")
	}
	// 请求体只能包含一个 JSON 对象，多余内容视为格式错误。
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return value, invalidRequest("请求体只能包含一个 JSON 对象")
	}
	return value, nil
}

// valueSource 是结构体标签绑定的取值来源。
type valueSource interface {
	Values(key string) []string
}

// querySource 以查询参数作为取值来源。
type querySource url.Values

// Values 返回同名查询参数的全部取值。
func (s querySource) Values(key string) []string {
	return url.Values(s)[key]
}

// headerSource 以请求头作为取值来源。
type headerSource http.Header

// Values 返回同名请求头的全部取值。
func (s headerSource) Values(key string) []string {
	return http.Header(s).Values(key)
}

// tagLabel 返回标签对应的中文来源名，用于错误文案。
func tagLabel(tag string) string {
	if tag == headerTag {
		return "请求头"
	}
	return "查询参数"
}

// bindTagged 按结构体标签把取值来源绑定到结构体。
//
// 绑定只支持现有接口真正用到的形态：字符串、整数、布尔、字符串切片及其指针；
// 其他类型属于生成期应当拒绝的签名，因此这里返回普通错误（映射为内部错误），
// 不伪装成请求参数错误。
func bindTagged[T any](source valueSource, tag string) (T, error) {
	var value T
	target := reflect.ValueOf(&value).Elem()
	if target.Kind() != reflect.Struct {
		return value, fmt.Errorf("参数类型 %s 必须是结构体", target.Type())
	}
	label := tagLabel(tag)
	for index := 0; index < target.NumField(); index++ {
		field := target.Type().Field(index)
		clause, ok := field.Tag.Lookup(tag)
		if !ok {
			continue
		}
		key := strings.TrimSpace(strings.Split(clause, ",")[0])
		if key == "" || key == "-" {
			continue
		}
		if err := assignTagged(target.Field(index), source.Values(key), label, key); err != nil {
			return value, err
		}
	}
	return value, nil
}

// assignTagged 把一个参数的取值写入结构体字段。
func assignTagged(field reflect.Value, raw []string, label string, key string) error {
	target := field
	if target.Kind() == reflect.Pointer {
		// 指针字段的语义是"调用方是否提供了这个参数"：参数缺席与参数为空值
		// （`?size=`）都属于未提供，字段保持 nil，由接口自己取默认值。
		if firstValue(raw) == "" {
			return nil
		}
		target.Set(reflect.New(target.Type().Elem()))
		target = target.Elem()
	}
	switch target.Kind() {
	case reflect.String:
		if value := firstValue(raw); value != "" {
			target.SetString(value)
		}
	case reflect.Slice:
		if target.Type().Elem().Kind() != reflect.String {
			return fmt.Errorf("%s %s 只支持字符串切片", label, key)
		}
		if items := splitValues(raw); len(items) > 0 {
			target.Set(reflect.ValueOf(items))
		}
	case reflect.Int, reflect.Int32, reflect.Int64:
		value := firstValue(raw)
		if value == "" {
			return nil
		}
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return invalidRequest("%s %s 必须是整数", label, key)
		}
		target.SetInt(parsed)
	case reflect.Bool:
		value := firstValue(raw)
		if value == "" {
			return nil
		}
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return invalidRequest("%s %s 必须是布尔值", label, key)
		}
		target.SetBool(parsed)
	default:
		return fmt.Errorf("%s %s 的字段类型 %s 不受支持", label, key, target.Type())
	}
	return nil
}

// firstValue 返回首个去掉首尾空白的取值。
func firstValue(raw []string) string {
	for _, value := range raw {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// splitValues 把多个参数值按逗号展开，忽略空白项。
//
// 现有列表接口的 status 既是重复参数也可能是逗号分隔写法，两种写法都要支持。
func splitValues(raw []string) []string {
	items := make([]string, 0, len(raw))
	for _, value := range raw {
		for _, item := range strings.Split(value, ",") {
			trimmed := strings.TrimSpace(item)
			if trimmed == "" {
				continue
			}
			items = append(items, trimmed)
		}
	}
	return items
}
