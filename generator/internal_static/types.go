package internal_static

import (
	"fmt"
	"math"
	"strconv"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func genEnum(g *protogen.GeneratedFile, e *protogen.Enum) {
	g.P(e.Comments.Leading, "type ", e.GoIdent, " int32")
	g.P("const (")
	for _, v := range e.Values {
		g.P(v.Comments.Leading, v.GoIdent, " ", e.GoIdent, " = ", v.Desc.Number())
		if alias := v.PrefixedAlias.GoName; alias != "" && alias != v.GoIdent.GoName {
			g.P(alias, " = ", v.GoIdent)
		}
	}
	g.P(")")
	g.P("func (v ", e.GoIdent, ") Enum() *", e.GoIdent, " { return &v }")
	// Keep names in a method, so programs that only pass enum values over the
	// wire don't need the name tables or package initialization code.
	g.P("func (v ", e.GoIdent, ") String() string {")
	g.P("switch v {")
	for _, v := range e.Values {
		if e.Desc.Values().ByNumber(v.Desc.Number()) == v.Desc {
			g.P("case ", v.GoIdent, ": return ", strconv.Quote(string(v.Desc.Name())))
		}
	}
	g.P("}")
	g.P("return ", protogen.GoImportPath("strconv").Ident("FormatInt"), "(int64(v), 10)")
	g.P("}")
}

func realOneof(f *protogen.Field) bool {
	return f.Oneof != nil && !f.Oneof.Desc.IsSynthetic()
}

// Messages and byte slices already distinguish absent from present-empty.
// A oneof wrapper represents the presence of its selected field.
func isPointer(f *protogen.Field) bool {
	return f.Desc.HasPresence() && !realOneof(f) && f.Message == nil && f.Desc.Kind() != protoreflect.BytesKind
}

func baseType(g *protogen.GeneratedFile, f *protogen.Field) string {
	switch f.Desc.Kind() {
	case protoreflect.BoolKind:
		return "bool"
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return "int32"
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return "uint32"
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return "int64"
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return "uint64"
	case protoreflect.FloatKind:
		return "float32"
	case protoreflect.DoubleKind:
		return "float64"
	case protoreflect.StringKind:
		return "string"
	case protoreflect.BytesKind:
		return "[]byte"
	case protoreflect.EnumKind:
		return g.QualifiedGoIdent(f.Enum.GoIdent)
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return "*" + g.QualifiedGoIdent(f.Message.GoIdent)
	default:
		panic("invalid field kind")
	}
}

func fieldType(g *protogen.GeneratedFile, f *protogen.Field) string {
	switch {
	case f.Desc.IsMap():
		return "map[" + baseType(g, f.Message.Fields[0]) + "]" + baseType(g, f.Message.Fields[1])
	case f.Desc.IsList():
		return "[]" + baseType(g, f)
	default:
		return baseType(g, f)
	}
}

// protogen reserves standard message methods and getters. Reserve static
// codec methods and all new accessors before emitting the fields and codecs.
func reserveStaticNames(m *protogen.Message) {
	used := map[string]bool{
		"Size": true, "Marshal": true, "MarshalAppend": true, "Unmarshal": true,
		"UnmarshalMerge": true, "CheckInitialized": true, "StaticName": true,
		"GetUnknown": true, "SetUnknown": true, "Reset": true,
	}
	unique := func(name string) string {
		for used[name] || used["Get"+name] || used["Set"+name] || used["Has"+name] || used["Clear"+name] {
			name += "_"
		}
		for _, prefix := range []string{"", "Get", "Set", "Has", "Clear"} {
			used[prefix+name] = true
		}
		return name
	}
	for _, f := range m.Fields {
		f.GoName = unique(f.GoName)
		if realOneof(f) && f.Oneof.Fields[0] == f {
			f.Oneof.GoName = unique(f.Oneof.GoName)
		}
	}
}

func genMessage(g *protogen.GeneratedFile, m *protogen.Message) {
	reserveStaticNames(m)
	g.P(m.Comments.Leading, "type ", m.GoIdent, " struct {")
	for _, f := range m.Fields {
		if realOneof(f) {
			if o := f.Oneof; o.Fields[0] == f {
				g.P(o.Comments.Leading, o.GoName, " is", o.GoIdent.GoName)
			}
			continue
		}
		typ := fieldType(g, f)
		if isPointer(f) {
			typ = "*" + typ
		}
		g.P(f.Comments.Leading, f.GoName, " ", typ)
	}
	g.P("unknownFields []byte")
	g.P("}")
	g.P("func (*", m.GoIdent, ") StaticName() string { return ", strconv.Quote(string(m.Desc.FullName())), " }")
	g.P("func (x *", m.GoIdent, ") Reset() { *x = ", m.GoIdent, "{} }")
	g.P("func (x *", m.GoIdent, ") GetUnknown() []byte { if x == nil { return nil }; return x.unknownFields }")
	g.P("func (x *", m.GoIdent, ") SetUnknown(v []byte) { x.unknownFields = v }")
	for _, o := range m.Oneofs {
		if o.Desc.IsSynthetic() {
			continue
		}
		group := "is" + o.GoIdent.GoName
		g.P("type ", group, " interface { ", group, "() }")
		for _, f := range o.Fields {
			g.P(f.Comments.Leading, "type ", f.GoIdent, " struct { ", f.GoName, " ", baseType(g, f), " }")
			g.P("func (*", f.GoIdent, ") ", group, "() {}")
		}
		g.P("func (x *", m.GoIdent, ") Get", o.GoName, "() ", group, " { if x == nil { return nil }; return x.", o.GoName, " }")
		g.P("func (x *", m.GoIdent, ") Has", o.GoName, "() bool { return x.Get", o.GoName, "() != nil }")
		g.P("func (x *", m.GoIdent, ") Clear", o.GoName, "() { x.", o.GoName, " = nil }")
	}
	for _, f := range m.Fields {
		genAccessors(g, m, f)
	}
}

func genAccessors(g *protogen.GeneratedFile, m *protogen.Message, f *protogen.Field) {
	typ, name := fieldType(g, f), f.GoName
	fallback := genDefault(g, m, f)
	g.P("func (x *", m.GoIdent, ") Get", name, "() ", typ, " {")
	switch {
	case realOneof(f):
		g.P("if w, ok := x.Get", f.Oneof.GoName, "().(*", f.GoIdent, "); ok && w != nil { return w.", name, " }")
	case isPointer(f):
		g.P("if x != nil && x.", name, " != nil { return *x.", name, " }")
	case f.Desc.HasDefault(): // bytes
		g.P("if x != nil && x.", name, " != nil { return x.", name, " }")
	default:
		g.P("if x != nil { return x.", name, " }")
	}
	g.P("return ", fallback)
	g.P("}")
	g.P("func (x *", m.GoIdent, ") Set", name, "(v ", typ, ") {")
	if f.Desc.HasPresence() && f.Desc.Kind() == protoreflect.BytesKind {
		g.P("if v == nil { v = []byte{} }")
	}
	switch {
	case realOneof(f):
		if f.Message != nil {
			g.P("if v == nil { x.", f.Oneof.GoName, " = nil; return }")
		}
		g.P("x.", f.Oneof.GoName, " = &", f.GoIdent, "{", name, ": v}")
	case isPointer(f):
		g.P("x.", name, " = &v")
	default:
		g.P("x.", name, " = v")
	}
	g.P("}")
	if realOneof(f) {
		g.P("func (x *", m.GoIdent, ") Has", name, "() bool { w, _ := x.Get", f.Oneof.GoName, "().(*", f.GoIdent, "); return w != nil }")
		g.P("func (x *", m.GoIdent, ") Clear", name, "() { if x.Has", name, "() { x.", f.Oneof.GoName, " = nil } }")
	} else if f.Desc.HasPresence() {
		g.P("func (x *", m.GoIdent, ") Has", name, "() bool { return x != nil && x.", name, " != nil }")
		g.P("func (x *", m.GoIdent, ") Clear", name, "() { x.", name, " = nil }")
	}
}

// genDefault emits explicit proto2/editions defaults and returns the expression
// used by a getter on an unset field or nil receiver.
func genDefault(g *protogen.GeneratedFile, m *protogen.Message, f *protogen.Field) string {
	if f.Desc.IsList() || f.Desc.IsMap() || f.Message != nil {
		return "nil"
	}
	if !f.Desc.HasDefault() {
		switch f.Desc.Kind() {
		case protoreflect.BytesKind:
			return "nil"
		case protoreflect.StringKind:
			return `""`
		case protoreflect.BoolKind:
			return "false"
		case protoreflect.EnumKind:
			return fmt.Sprintf("%s(%d)", baseType(g, f), f.Enum.Values[0].Desc.Number())
		default:
			return "0"
		}
	}
	name := "Default_" + m.GoIdent.GoName + "_" + f.GoName
	def := f.Desc.Default()
	decl, value := "const", fmt.Sprint(def.Interface())
	switch f.Desc.Kind() {
	case protoreflect.BytesKind:
		g.P("var ", name, " = []byte(", strconv.Quote(string(def.Bytes())), ")")
		return "append([]byte(nil), " + name + "...)"
	case protoreflect.StringKind:
		value = strconv.Quote(def.String())
	case protoreflect.DoubleKind, protoreflect.FloatKind:
		const mathPkg = protogen.GoImportPath("math")
		switch v := def.Float(); {
		case math.IsNaN(v):
			decl, value = "var", g.QualifiedGoIdent(mathPkg.Ident("NaN"))+"()"
		case math.IsInf(v, 0):
			decl, value = "var", g.QualifiedGoIdent(mathPkg.Ident("Inf"))+fmt.Sprintf("(%d)", int(math.Copysign(1, v)))
		case v == 0 && math.Signbit(v):
			decl, value = "var", g.QualifiedGoIdent(mathPkg.Ident("Copysign"))+"(0, -1)"
		}
	}
	g.P(decl, " ", name, " = ", baseType(g, f), "(", value, ")")
	return name
}
