package internal_static

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
)

// Extensions are typed keys rather than global registrations. Reuse the field
// decoder for each key so that packed lists and submessage merges behave the
// same as normal fields. No extension code is reachable unless the key is used.
func genExtension(g *protogen.GeneratedFile, x *protogen.Extension) error {
	if strings.HasPrefix(string(x.Extendee.GoIdent.GoImportPath), "google.golang.org/protobuf/types/") {
		return fmt.Errorf("mode=static: extension %s requires a static extendee", x.Desc.FullName())
	}
	if err := checkFieldType(x); err != nil {
		return err
	}
	c := codec{g}
	t := fieldType(g, x)
	wrapper := x.GoIdent.GoImportPath.Ident("extension_" + x.GoIdent.GoName)
	f := *x
	f.GoName = "Value"
	m := &protogen.Message{GoIdent: wrapper, Fields: []*protogen.Field{&f}}
	typ := t
	if isPointer(&f) {
		typ = "*" + typ
	}
	c.P("type ", wrapper, " struct {Value ", typ, "; unknownFields []byte}")
	c.P("func (x *", wrapper, ") Reset(){ *x=", wrapper, "{} }")
	genAccessors(g, m, &f)
	c.unmarshal(m)
	c.P("var E_", x.GoIdent.GoName, " = &", c.rt("Extension"), "[*", x.Extendee.GoIdent, ",", t, "]{")
	c.P("Number:", x.Desc.Number(), ", WireType:", wireType(x), ", Packable:", x.Desc.IsList() && packable(x), ",")
	c.P("Encode:func(v ", t, ")([]byte,error){ var b []byte")
	w := writer{codec: c}
	if x.Desc.IsList() {
		w.list(x, "v")
	} else {
		w.single(x, "v", true)
	}
	c.P("return b,nil },")
	c.P("Decode:func(b []byte)(", t, ",error){var x ", wrapper, "; err:=x.Unmarshal(b);return x.GetValue(),err},")
	c.P("}")
	return nil
}
