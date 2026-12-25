package store

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOffice(t *testing.T) {
	root := t.TempDir()
	for _, test := range []struct {
		ext     string
		members map[string]string
		want    string
	}{
		{"xlsx", map[string]string{"xl/workbook.xml": `<sheets><sheet name="請求"/></sheets>`, "xl/sharedStrings.xml": `<sst><si><t>単価</t></si></sst>`, "xl/worksheets/sheet1.xml": `<row><c r="A1" t="s"><v>0</v></c><c r="B1" t="e"><f>1/0</f><v>#DIV/0!</v></c></row>`}, "B1 =1/0 → エラー #DIV/0!"},
		{"xlsx", map[string]string{"xl/workbook.xml": `<sheets xmlns:r="relationships"><sheet name="先頭" r:id="r3"/><sheet name="末尾" r:id="r7"/></sheets>`, "xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r7" Target="/xl/worksheets/sheet1.xml"/></Relationships>`, "xl/worksheets/sheet1.xml": `<row><c r="A1" t="s"><v>0</v></c><c r="B1" t="inlineStr"><is><r><t>明</t></r><r><t>細</t></r></is></c></row>`, "xl/sharedStrings.xml": `<sst><si><t>単価</t></si></sst>`}, "末尾 (xl/worksheets/sheet1.xml)\nA1 単価\nB1 明細"},
		{"docx", map[string]string{"word/document.xml": `<p><t>見出し</t></p>`}, "見出し"},
		{"pptx", map[string]string{"ppt/slides/slide2.xml": `<a><sp><cNvPr id="2" name="開始"/><t>発表</t></sp><cxnSp><stCxn id="2"/><endCxn id="3"/></cxnSp></a>`}, "接続 2 → 3"},
	} {
		path := filepath.Join(root, test.ext)
		f, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		w := zip.NewWriter(f)
		for name, content := range test.members {
			part, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(part, content); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		text := officeText(path)
		if test.ext == "xlsx" {
			text = excelText(path)
			if !strings.Contains(text, "単価") {
				t.Fatal(text)
			}
		}
		if !strings.Contains(text, test.want) {
			t.Fatal(text)
		}
	}
	if text := csvText([]byte("金額,備考\n100,\n未定,仮\n欠落")); !strings.Contains(text, "型混在") || !strings.Contains(text, "列数") {
		t.Fatal(text)
	}
}
