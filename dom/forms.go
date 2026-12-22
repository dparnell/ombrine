package dom

import (
	"strconv"
	"strings"
)

// formState holds the dynamic state of form controls (HTML "dirty value
// flag", checkedness, selectedness, ...).
type formState struct {
	value         string
	valueDirty    bool
	checked       bool
	checkedDirty  bool
	selected      bool
	selectedDirty bool
	indeterminate bool
}

func (n *Node) formData() *formState {
	r := n.rareData()
	if r.form == nil {
		r.form = &formState{
			checked:  n.LocalName == "input" && n.HasAttribute("checked"),
			selected: n.LocalName == "option" && n.HasAttribute("selected"),
		}
	}
	return r.form
}

var inputTypes = map[string]bool{
	"hidden": true, "text": true, "search": true, "tel": true, "url": true, "email": true,
	"password": true, "date": true, "month": true, "week": true, "time": true,
	"datetime-local": true, "number": true, "range": true, "color": true, "checkbox": true,
	"radio": true, "file": true, "submit": true, "image": true, "reset": true, "button": true,
}

// InputType returns the state of an <input>'s type attribute (lowercase,
// "text" for missing/invalid values).
func (n *Node) InputType() string {
	t := asciiLower(n.GetAttr("type"))
	if inputTypes[t] {
		return t
	}
	return "text"
}

// IsFormControl reports whether n is a button, input, select, textarea,
// fieldset, output, option or optgroup element.
func (n *Node) IsFormControl() bool {
	if !n.IsHTML() {
		return false
	}
	switch n.LocalName {
	case "button", "input", "select", "textarea", "fieldset", "output", "option", "optgroup":
		return true
	}
	return false
}

func inputValueMode(t string) string {
	switch t {
	case "hidden", "submit", "image", "reset", "button":
		return "default"
	case "checkbox", "radio":
		return "default/on"
	case "file":
		return "filename"
	}
	return "value"
}

func stripNewlines(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return strings.NewReplacer("\r", "", "\n", "").Replace(s)
}

// sanitizeInputValue implements the value sanitization algorithms (subset).
func sanitizeInputValue(t, v string) string {
	switch t {
	case "text", "search", "tel", "password":
		return stripNewlines(v)
	case "url", "email":
		return TrimASCIIWhitespace(stripNewlines(v))
	case "number":
		v = TrimASCIIWhitespace(v)
		if _, err := strconv.ParseFloat(v, 64); err != nil || v == "" ||
			strings.ContainsAny(v, "xXpP_") || strings.HasPrefix(v, "+") ||
			strings.EqualFold(v, "inf") || strings.EqualFold(v, "infinity") || strings.EqualFold(v, "nan") ||
			strings.EqualFold(v, "+inf") || strings.EqualFold(v, "-inf") {
			return ""
		}
		return v
	case "range":
		f, err := strconv.ParseFloat(TrimASCIIWhitespace(v), 64)
		if err != nil {
			return "50"
		}
		if f < 0 {
			f = 0
		}
		if f > 100 {
			f = 100
		}
		return strconv.FormatFloat(f, 'f', -1, 64)
	case "color":
		if len(v) == 7 && v[0] == '#' {
			for i := 1; i < 7; i++ {
				c := v[i]
				if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
					return "#000000"
				}
			}
			return asciiLower(v)
		}
		return "#000000"
	}
	return v
}

// Value implements the value IDL attribute of input, textarea, select,
// option, button (and the value content attribute of other elements).
func (n *Node) Value() string {
	if !n.IsHTML() {
		return n.GetAttr("value")
	}
	switch n.LocalName {
	case "input":
		t := n.InputType()
		switch inputValueMode(t) {
		case "default":
			return n.GetAttr("value")
		case "default/on":
			if v, ok := n.getAttrNoNS("value"); ok {
				return v
			}
			return "on"
		case "filename":
			if n.rare != nil && n.rare.form != nil {
				return n.rare.form.value
			}
			return ""
		}
		if n.rare != nil && n.rare.form != nil && n.rare.form.valueDirty {
			return n.rare.form.value
		}
		return sanitizeInputValue(t, n.GetAttr("value"))
	case "textarea":
		if n.rare != nil && n.rare.form != nil && n.rare.form.valueDirty {
			return n.rare.form.value
		}
		return normalizeNewlines(n.ChildTextContent())
	case "select":
		if o := n.SelectedOption(); o != nil {
			return o.Value()
		}
		return ""
	case "option":
		if v, ok := n.getAttrNoNS("value"); ok {
			return v
		}
		return n.OptionText()
	}
	return n.GetAttr("value")
}

func normalizeNewlines(s string) string {
	if !strings.Contains(s, "\r") {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// SetValue implements the value IDL attribute setter.
func (n *Node) SetValue(v string) error {
	if !n.IsHTML() {
		n.SetAttribute("value", v)
		return nil
	}
	switch n.LocalName {
	case "input":
		t := n.InputType()
		switch inputValueMode(t) {
		case "default", "default/on":
			n.SetAttribute("value", v)
		case "filename":
			if v != "" {
				return newErr("InvalidStateError", "cannot set the value of a file input")
			}
			n.formData().value = ""
		default:
			f := n.formData()
			f.value = sanitizeInputValue(t, v)
			f.valueDirty = true
			n.OwnerDocument.bump()
		}
	case "textarea":
		f := n.formData()
		f.value = normalizeNewlines(v)
		f.valueDirty = true
		n.OwnerDocument.bump()
	case "select":
		found := false
		for _, o := range n.Options() {
			f := o.formData()
			f.selectedDirty = true
			if !found && o.Value() == v {
				f.selected = true
				found = true
			} else {
				f.selected = false
			}
		}
		n.OwnerDocument.bump()
	default:
		n.SetAttribute("value", v)
	}
	return nil
}

// DefaultValue implements defaultValue (input: value attribute; textarea:
// child text content).
func (n *Node) DefaultValue() string {
	if n.IsHTMLElement("textarea") {
		return n.ChildTextContent()
	}
	return n.GetAttr("value")
}

// SetDefaultValue implements the defaultValue setter.
func (n *Node) SetDefaultValue(v string) {
	if n.IsHTMLElement("textarea") {
		n.SetTextContent(v)
		return
	}
	n.SetAttribute("value", v)
}

// ValueDirty reports the dirty value flag.
func (n *Node) ValueDirty() bool {
	return n.rare != nil && n.rare.form != nil && n.rare.form.valueDirty
}

// ResetFormControl implements the reset algorithm for input/textarea/select.
func (n *Node) ResetFormControl() {
	if !n.IsHTML() {
		return
	}
	switch n.LocalName {
	case "input", "textarea":
		f := n.formData()
		f.valueDirty = false
		f.checkedDirty = false
		f.value = ""
		f.checked = n.HasAttribute("checked")
	case "select":
		for _, o := range n.Options() {
			f := o.formData()
			f.selected = o.HasAttribute("selected")
			f.selectedDirty = false
		}
	}
	n.OwnerDocument.bump()
}

// Checked returns the checkedness of an input element.
func (n *Node) Checked() bool {
	if !n.IsHTMLElement("input") {
		return false
	}
	return n.formData().checked
}

// SetChecked implements the checked IDL setter (sets the dirty checkedness
// flag and unchecks other radio buttons in the group).
func (n *Node) SetChecked(v bool) {
	if !n.IsHTMLElement("input") {
		return
	}
	f := n.formData()
	f.checked = v
	f.checkedDirty = true
	if v && n.InputType() == "radio" {
		n.uncheckRadioGroup()
	}
	n.OwnerDocument.bump()
}

// setCheckedness changes checkedness without touching the dirty flag
// (radio group side-effects).
func (n *Node) setCheckedness(v bool) {
	n.formData().checked = v
	n.OwnerDocument.bump()
}

// DefaultChecked reflects the checked content attribute.
func (n *Node) DefaultChecked() bool { return n.HasAttribute("checked") }

// Indeterminate returns the indeterminate IDL attribute.
func (n *Node) Indeterminate() bool {
	return n.rare != nil && n.rare.form != nil && n.rare.form.indeterminate
}

// SetIndeterminate sets the indeterminate IDL attribute.
func (n *Node) SetIndeterminate(v bool) {
	n.formData().indeterminate = v
	n.OwnerDocument.bump()
}

// RadioGroup returns the radio buttons in n's radio button group (including n).
func (n *Node) RadioGroup() []*Node {
	name := n.GetAttr("name")
	if name == "" || !n.IsHTMLElement("input") {
		return []*Node{n}
	}
	owner := n.FormOwner()
	var out []*Node
	n.Root().Walk(func(x *Node) bool {
		if x.IsHTMLElement("input") && x.InputType() == "radio" && x.GetAttr("name") == name &&
			x.FormOwner() == owner {
			out = append(out, x)
		}
		return true
	})
	return out
}

func (n *Node) uncheckRadioGroup() {
	for _, x := range n.RadioGroup() {
		if x != n && x.Checked() {
			x.setCheckedness(false)
		}
	}
}

// FormOwner returns the form element the control is associated with: the
// element referenced by the form attribute, else the nearest ancestor form.
func (n *Node) FormOwner() *Node {
	if !n.IsHTML() {
		return nil
	}
	if f, ok := n.UserData("formOwner").(*Node); ok && f != nil && f.Root() == n.Root() {
		if _, has := n.getAttrNoNS("form"); !has {
			return f
		}
	}
	if id, ok := n.getAttrNoNS("form"); ok {
		if n.IsConnected() {
			f := n.OwnerDocument.GetElementByID(id)
			if f.IsHTMLElement("form") {
				return f
			}
		}
		return nil
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if p.IsHTMLElement("form") {
			return p
		}
	}
	return nil
}

// FormElements returns the listed form-associated elements whose form owner is form.
func (n *Node) FormElements() []*Node {
	var out []*Node
	n.Root().Walk(func(x *Node) bool {
		if x.IsHTML() {
			switch x.LocalName {
			case "button", "fieldset", "input", "object", "output", "select", "textarea":
				if x.FormOwner() == n {
					out = append(out, x)
				}
			}
		}
		return true
	})
	return out
}

// ---------------------------------------------------------------------------
// select / option

// Options returns the select's list of options (option descendants not
// inside a nested select or datalist).
func (n *Node) Options() []*Node {
	var out []*Node
	if n.IsHTMLElement("datalist") || n.IsHTMLElement("select") {
		n.Descendants2(func(x *Node) bool {
			if x.IsHTMLElement("option") {
				out = append(out, x)
				return true
			}
			if x.IsHTMLElement("select") || x.IsHTMLElement("datalist") {
				return false
			}
			return true
		})
	}
	return out
}

// Descendants2 is like Walk over descendants, skipping children when fn returns false.
func (n *Node) Descendants2(fn func(*Node) bool) {
	for x := n.FirstChild; x != nil; {
		if fn(x) && x.FirstChild != nil {
			x = x.FirstChild
			continue
		}
		x = x.NextSkippingChildren(n)
	}
}

// IsMultipleSelect reports whether a select has the multiple attribute.
func (n *Node) IsMultipleSelect() bool { return n.HasAttribute("multiple") }

// SelectedIndex implements select.selectedIndex.
func (n *Node) SelectedIndex() int {
	opts := n.Options()
	if n.IsMultipleSelect() {
		for i, o := range opts {
			if o.formData().selected {
				return i
			}
		}
		return -1
	}
	last := -1
	for i, o := range opts {
		if o.formData().selected {
			last = i
		}
	}
	if last >= 0 {
		return last
	}
	size := 1
	if s, err := strconv.Atoi(TrimASCIIWhitespace(n.GetAttr("size"))); err == nil && s > 0 {
		size = s
	}
	if size == 1 {
		for i, o := range opts {
			if !o.IsDisabled() {
				return i
			}
		}
	}
	return -1
}

// SetSelectedIndex implements the select.selectedIndex setter.
func (n *Node) SetSelectedIndex(idx int) {
	for i, o := range n.Options() {
		f := o.formData()
		f.selected = i == idx
		f.selectedDirty = true
	}
	n.OwnerDocument.bump()
}

// SelectedOption returns the option at SelectedIndex, or nil.
func (n *Node) SelectedOption() *Node {
	i := n.SelectedIndex()
	if i < 0 {
		return nil
	}
	return n.Options()[i]
}

// SelectedOptions returns all selected options.
func (n *Node) SelectedOptions() []*Node {
	if !n.IsMultipleSelect() {
		if o := n.SelectedOption(); o != nil {
			return []*Node{o}
		}
		return nil
	}
	var out []*Node
	for _, o := range n.Options() {
		if o.formData().selected {
			out = append(out, o)
		}
	}
	return out
}

// OwnerSelect returns the select element an option belongs to.
func (n *Node) OwnerSelect() *Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.IsHTMLElement("select") {
			return p
		}
		if p.IsHTMLElement("datalist") {
			return nil
		}
	}
	return nil
}

// Selected implements option.selected.
func (n *Node) Selected() bool {
	if !n.IsHTMLElement("option") {
		return false
	}
	if sel := n.OwnerSelect(); sel != nil && !sel.IsMultipleSelect() {
		return sel.SelectedOption() == n
	}
	return n.formData().selected
}

// SetSelected implements the option.selected setter.
func (n *Node) SetSelected(v bool) {
	if !n.IsHTMLElement("option") {
		return
	}
	f := n.formData()
	f.selected = v
	f.selectedDirty = true
	if sel := n.OwnerSelect(); v && sel != nil && !sel.IsMultipleSelect() {
		for _, o := range sel.Options() {
			if o != n {
				o.formData().selected = false
			}
		}
	}
	n.OwnerDocument.bump()
}

// DefaultSelected reflects the selected content attribute.
func (n *Node) DefaultSelected() bool { return n.HasAttribute("selected") }

// OptionText implements option.text: descendant text excluding script
// elements, with whitespace stripped and collapsed.
func (n *Node) OptionText() string {
	var sb strings.Builder
	n.Descendants2(func(x *Node) bool {
		if x.IsHTMLElement("script") || x.Is(NamespaceSVG, "script") {
			return false
		}
		if x.IsText() {
			sb.WriteString(x.Data)
		}
		return true
	})
	return StripAndCollapseWhitespace(sb.String())
}

// ---------------------------------------------------------------------------
// disabled / readonly / required

// IsDisabled reports whether the element is "actually disabled" (matches :disabled).
func (n *Node) IsDisabled() bool {
	if !n.IsHTML() {
		return false
	}
	switch n.LocalName {
	case "button", "input", "select", "textarea", "fieldset", "output":
		if n.HasAttribute("disabled") {
			return n.LocalName != "output"
		}
		if n.LocalName == "output" {
			return false
		}
		return n.inDisabledFieldset()
	case "optgroup":
		return n.HasAttribute("disabled")
	case "option":
		if n.HasAttribute("disabled") {
			return true
		}
		p := n.Parent
		return p.IsHTMLElement("optgroup") && p.HasAttribute("disabled")
	}
	return false
}

func (n *Node) inDisabledFieldset() bool {
	child := n
	for p := n.Parent; p != nil; child, p = p, p.Parent {
		if p.IsHTMLElement("fieldset") && p.HasAttribute("disabled") {
			// not disabled if inside the fieldset's first legend child
			var firstLegend *Node
			for c := p.FirstChild; c != nil; c = c.NextSibling {
				if c.IsHTMLElement("legend") {
					firstLegend = c
					break
				}
			}
			if firstLegend == nil || child != firstLegend {
				return true
			}
		}
	}
	return false
}

// CanBeDisabled reports whether :enabled/:disabled apply to the element.
func (n *Node) CanBeDisabled() bool {
	if !n.IsHTML() {
		return false
	}
	switch n.LocalName {
	case "button", "input", "select", "textarea", "fieldset", "optgroup", "option":
		return true
	}
	return false
}

// IsReadOnly reports whether :read-only matches (inverse of :read-write).
func (n *Node) IsReadOnly() bool {
	if n.IsHTMLElement("input") {
		switch n.InputType() {
		case "hidden", "range", "color", "checkbox", "radio", "file", "submit", "image", "reset", "button":
			return true
		}
		return n.HasAttribute("readonly") || n.IsDisabled()
	}
	if n.IsHTMLElement("textarea") {
		return n.HasAttribute("readonly") || n.IsDisabled()
	}
	return !n.IsContentEditable()
}

// IsContentEditable reports whether the element is editable via contenteditable.
func (n *Node) IsContentEditable() bool {
	for x := n; x != nil && x.Type == ElementNode; x = x.Parent {
		if v, ok := x.getAttrNoNS("contenteditable"); ok {
			switch asciiLower(v) {
			case "", "true", "plaintext-only":
				return true
			case "false":
				return false
			}
		}
	}
	return false
}

// SelectedContent returns the select's selectedcontent element (the first
// selectedcontent descendant not inside a nested select), or nil.
func (n *Node) SelectedContent() *Node {
	var found *Node
	n.Descendants2(func(x *Node) bool {
		if found != nil {
			return false
		}
		if x.IsHTMLElement("selectedcontent") {
			found = x
			return false
		}
		return !x.IsHTMLElement("select")
	})
	return found
}

// MaybeCloneIntoSelectedContent implements "maybe clone an option into
// selectedcontent": if the option is its select's selected option, its
// children are cloned into the select's selectedcontent element.
func (n *Node) MaybeCloneIntoSelectedContent() {
	if !n.IsHTMLElement("option") {
		return
	}
	sel := n.OwnerSelect()
	if sel == nil || sel.IsMultipleSelect() {
		return
	}
	sc := sel.SelectedContent()
	if sc == nil || sel.SelectedOption() != n {
		return
	}
	frag := n.OwnerDocument.CreateDocumentFragment()
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		frag.appendChildFast(c.Clone(true))
	}
	sc.replaceAll(frag)
}
