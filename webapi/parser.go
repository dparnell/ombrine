package webapi

import (
	"strings"

	"browser/dom"
	"browser/html"
	"browser/js"
	"browser/xml"
)

// serializeChildren implements the innerHTML getter (HTML or XML
// serialization depending on the node document).
func (w *Window) serializeChildren(n *dom.Node) string {
	if n.OwnerDocument != nil && !n.OwnerDocument.IsHTML {
		var b strings.Builder
		target := n
		if n.TemplateContent != nil {
			target = n.TemplateContent
		}
		for c := target.FirstChild; c != nil; c = c.NextSibling {
			serializeXML(&b, c, nsContext{}, 0)
		}
		return b.String()
	}
	return html.SerializeChildren(n)
}

func (w *Window) serializeNode(n *dom.Node) string {
	if n.OwnerDocument != nil && !n.OwnerDocument.IsHTML {
		return XMLString(n)
	}
	return html.Serialize(n)
}

// setInnerXML implements innerHTML for elements of XML documents.
func (w *Window) setInnerXML(n *dom.Node, s string) error {
	// Parse as the content of a wrapper element with the element's
	// namespace as default namespace.
	ns := n.Namespace
	src := `<__wrap xmlns="` + escapeXMLAttr(ns) + `">` + s + `</__wrap>`
	d, err := xml.ParseString(src, xml.Options{})
	if err != nil {
		return DOMErr("SyntaxError", "The provided markup is not well-formed XML.")
	}
	root := d.DocumentElement()
	frag := n.OwnerDocument.CreateDocumentFragment()
	for c := root.FirstChild; c != nil; c = root.FirstChild {
		c.Remove()
		an, err := n.OwnerDocument.AdoptNode(c)
		if err != nil {
			return err
		}
		frag.AppendChild(an)
	}
	return n.ReplaceChildren(frag)
}

// XMLString serializes n with the XML serialization algorithm.
func XMLString(n *dom.Node) string {
	var b strings.Builder
	serializeXML(&b, n, nsContext{}, 0)
	return b.String()
}

type nsContext struct {
	defNS    string
	prefixes map[string]string // prefix -> ns
}

func (c nsContext) with(prefix, ns string) nsContext {
	m := make(map[string]string, len(c.prefixes)+1)
	for k, v := range c.prefixes {
		m[k] = v
	}
	m[prefix] = ns
	return nsContext{defNS: c.defNS, prefixes: m}
}

func escapeXMLText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func escapeXMLAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\t", "&#x9;", "\n", "&#xA;", "\r", "&#xD;").Replace(s)
}

func serializeXML(b *strings.Builder, n *dom.Node, ctx nsContext, depth int) {
	if depth > 1000 {
		return
	}
	switch n.Type {
	case dom.DocumentNode, dom.DocumentFragmentNode:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			serializeXML(b, c, ctx, depth+1)
		}
	case dom.DocumentTypeNode:
		b.WriteString("<!DOCTYPE " + n.Name)
		if n.PublicID != "" {
			b.WriteString(` PUBLIC "` + n.PublicID + `"`)
		} else if n.SystemID != "" {
			b.WriteString(" SYSTEM")
		}
		if n.SystemID != "" {
			b.WriteString(` "` + n.SystemID + `"`)
		}
		b.WriteString(">")
	case dom.TextNode:
		b.WriteString(escapeXMLText(n.Data))
	case dom.CDATASectionNode:
		b.WriteString("<![CDATA[" + n.Data + "]]>")
	case dom.CommentNode:
		b.WriteString("<!--" + n.Data + "-->")
	case dom.ProcessingInstructionNode:
		b.WriteString("<?" + n.Target + " " + n.Data + "?>")
	case dom.ElementNode:
		qn := n.LocalName
		if n.Prefix != "" {
			qn = n.Prefix + ":" + n.LocalName
		}
		b.WriteString("<" + qn)
		// namespace declaration for the element
		if n.Prefix == "" {
			if n.Namespace != ctx.defNS {
				if !hasAttr(n, "", "xmlns") {
					b.WriteString(` xmlns="` + escapeXMLAttr(n.Namespace) + `"`)
				}
				ctx.defNS = n.Namespace
			}
		} else if ctx.prefixes[n.Prefix] != n.Namespace {
			if !hasAttr(n, dom.NamespaceXMLNS, n.Prefix) {
				b.WriteString(" xmlns:" + n.Prefix + `="` + escapeXMLAttr(n.Namespace) + `"`)
			}
			ctx = ctx.with(n.Prefix, n.Namespace)
		}
		for _, a := range n.Attrs {
			name := a.Name
			if a.Namespace == dom.NamespaceXMLNS {
				if a.Name == "xmlns" {
					ctx.defNS = a.Value
				} else {
					name = "xmlns:" + a.Name
					ctx = ctx.with(a.Name, a.Value)
				}
			} else if a.Namespace == dom.NamespaceXML {
				name = "xml:" + a.Name
			} else if a.Namespace == dom.NamespaceXLink {
				name = "xlink:" + a.Name
				if ctx.prefixes["xlink"] != dom.NamespaceXLink {
					b.WriteString(` xmlns:xlink="` + dom.NamespaceXLink + `"`)
					ctx = ctx.with("xlink", dom.NamespaceXLink)
				}
			} else if a.Namespace != "" && a.Prefix != "" {
				name = a.Prefix + ":" + a.Name
				if ctx.prefixes[a.Prefix] != a.Namespace {
					b.WriteString(" xmlns:" + a.Prefix + `="` + escapeXMLAttr(a.Namespace) + `"`)
					ctx = ctx.with(a.Prefix, a.Namespace)
				}
			}
			b.WriteString(" " + name + `="` + escapeXMLAttr(a.Value) + `"`)
		}
		kids := n.FirstChild
		if n.TemplateContent != nil {
			kids = n.TemplateContent.FirstChild
		}
		if kids == nil {
			if n.Namespace == dom.NamespaceHTML {
				if dom.IsVoidElement(n.LocalName) {
					b.WriteString(" />")
				} else {
					b.WriteString("></" + qn + ">")
				}
			} else {
				b.WriteString("/>")
			}
			return
		}
		b.WriteString(">")
		for c := kids; c != nil; c = c.NextSibling {
			serializeXML(b, c, ctx, depth+1)
		}
		b.WriteString("</" + qn + ">")
	}
}

func hasAttr(n *dom.Node, ns, name string) bool {
	for _, a := range n.Attrs {
		if a.Namespace == ns && a.Name == name {
			return true
		}
	}
	return false
}

// installParsers defines DOMParser, XMLSerializer and DOMImplementation.
func (w *Window) installParsers() {
	w.installImplementation()
	dp := w.DefineClass("DOMParser", "", func(c *Call) js.Value {
		c.This.Object().SetHost(&struct{ dp bool }{true})
		return js.Undefined
	}, 0)
	dp.Method("parseFromString", 2, func(c *Call) js.Value {
		c.Need(2)
		src, typ := c.Str(0), c.Str(1)
		switch typ {
		case "text/html":
			d := html.ParseString(src, html.ParseOptions{URL: w.doc.URL})
			d.ScriptingEnabled = false
			d.ReadyState = "complete"
			return w.Wrap(&d.Node)
		case "text/xml", "application/xml", "application/xhtml+xml", "image/svg+xml":
			d, err := xml.ParseString(src, xml.Options{URL: w.doc.URL, ContentType: typ})
			if err != nil {
				// parsererror document
				d = dom.NewXMLDocument()
				d.URL = w.doc.URL
				d.ContentType = typ
				pe := d.NewElement("http://www.mozilla.org/newlayout/xml/parsererror.xml", "parsererror")
				pe.AppendChild(d.CreateTextNode(err.Error()))
				d.AppendChild(pe)
			}
			return w.Wrap(&d.Node)
		}
		c.TypeError("The provided value '%s' is not a valid enum value of type DOMParserSupportedType.", typ)
		return js.Undefined
	})
	xs := w.DefineClass("XMLSerializer", "", func(c *Call) js.Value {
		c.This.Object().SetHost(&struct{ xs bool }{true})
		return js.Undefined
	}, 0)
	xs.Method("serializeToString", 1, func(c *Call) js.Value {
		c.Need(1)
		n := c.NodeArg(0)
		return Str(XMLString(n))
	})
}
