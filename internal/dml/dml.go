package dml

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// HundredPercent is 100 % in the thousandths of a percent of DrawingML.
const HundredPercent = 100000

// an names an element of DrawingML.
func an(local string) xml.Name { return xml.Name{Space: opc.NSDrawing, Local: local} }

func attr(se xml.StartElement, local string) string {
	v, _ := xmlx.Attr(se, "", local)
	return strings.TrimSpace(v)
}

// number returns the attribute local of se as an integer, 0 for none.
func number(se xml.StartElement, local string) int64 {
	v, _ := strconv.ParseInt(attr(se, local), 10, 64)
	return v
}

// on reports whether the boolean attribute value v is true.
func on(v string) bool { return v == "1" || v == "true" || v == "on" }
