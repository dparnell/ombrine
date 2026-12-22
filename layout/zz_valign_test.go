package layout

import "testing"

func TestCellVerticalAlignMiddleOnce(t *testing.T) {
	p := layoutHTML(t, reset+`<table style="border-spacing:0"><tr>
	<td id=c1 style="vertical-align:middle;padding:0"><div id=m style="height:20px;width:50px"></div></td>
	<td style="vertical-align:middle;padding:0"><div id=b style="height:20px;width:50px;margin:0"></div></td>
	<td style="padding:0"><div style="height:120px"></div></td></tr></table>`, 800, 600)
	p.expectY("m", 50)
	p.expectY("b", 50)
}
