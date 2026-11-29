package kardex

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jung-kurt/gofpdf"
	"kardex-pdf-service/internal/config"
	"kardex-pdf-service/internal/tracker"
)

func TestCalculateMetrics(t *testing.T) {
	cfg := config.Default()
	gen := NewGenerator(Institution{RazonSocial: "Test", RUC: "12345678"}, "Periodo: Test", cfg, "L", "simple", false)

	insumos := []KardexInsumo{
		{
			Kardex: KardexData{
				Movimientos: make([]KardexMovimiento, 5),
			},
		},
		{
			Kardex: KardexData{
				Movimientos: make([]KardexMovimiento, 3),
			},
		},
		{
			Kardex: KardexData{
				Movimientos: []KardexMovimiento{}, // 0 movimientos
			},
		},
	}

	metrics := gen.CalculateMetrics(insumos)

	if metrics.TotalItems != 3 {
		t.Errorf("TotalItems = %d, want 3", metrics.TotalItems)
	}
	if metrics.TotalMovements != 8 {
		t.Errorf("TotalMovements = %d, want 8", metrics.TotalMovements)
	}
}

func TestCalculateMetricsEmpty(t *testing.T) {
	cfg := config.Default()
	gen := NewGenerator(Institution{}, "", cfg, "L", "simple", false)

	metrics := gen.CalculateMetrics([]KardexInsumo{})

	if metrics.TotalItems != 0 {
		t.Errorf("TotalItems = %d, want 0", metrics.TotalItems)
	}
	if metrics.TotalMovements != 0 {
		t.Errorf("TotalMovements = %d, want 0", metrics.TotalMovements)
	}
}

func TestCreateOptimizedBatches(t *testing.T) {
	cfg := config.Default()
	cfg.ItemsPerBatch = 2 // 2 insumos por batch para test

	gen := NewGenerator(Institution{}, "", cfg, "L", "", false)

	insumos := []KardexInsumo{
		{Kardex: KardexData{Movimientos: make([]KardexMovimiento, 10)}},
		{Kardex: KardexData{Movimientos: make([]KardexMovimiento, 20)}},
		{Kardex: KardexData{Movimientos: make([]KardexMovimiento, 30)}},
		{Kardex: KardexData{Movimientos: make([]KardexMovimiento, 40)}},
		{Kardex: KardexData{Movimientos: make([]KardexMovimiento, 50)}},
	}

	batches := gen.createOptimizedBatches(insumos)

	// 5 insumos / 2 per batch = 3 batches (2, 2, 1)
	if len(batches) != 3 {
		t.Errorf("Expected 3 batches, got %d", len(batches))
	}
	if len(batches[0]) != 2 {
		t.Errorf("Batch 0 should have 2 items, got %d", len(batches[0]))
	}
	if len(batches[1]) != 2 {
		t.Errorf("Batch 1 should have 2 items, got %d", len(batches[1]))
	}
	if len(batches[2]) != 1 {
		t.Errorf("Batch 2 should have 1 item, got %d", len(batches[2]))
	}
}

func TestCreateOptimizedBatchesMovementLimit(t *testing.T) {
	cfg := config.Default()
	cfg.ItemsPerBatch = 100
	cfg.MaxMovementsPerBatch = 50

	gen := NewGenerator(Institution{}, "", cfg, "L", "", false)

	insumos := []KardexInsumo{
		{Kardex: KardexData{Movimientos: make([]KardexMovimiento, 30)}},
		{Kardex: KardexData{Movimientos: make([]KardexMovimiento, 30)}}, // 60 total > 50, split
		{Kardex: KardexData{Movimientos: make([]KardexMovimiento, 10)}},
	}

	batches := gen.createOptimizedBatches(insumos)

	// First batch: insumo 0 (30 mov) — fits (empty batch)
	// Second batch: insumo 1 (30 mov) — empty batch, fits alone
	// Still in batch 2: insumo 2 (10 mov) — 30+10=40 < 50, fits
	// Result: 2 batches [0], [1, 2]
	if len(batches) != 2 {
		t.Errorf("Expected 2 batches (movement limit), got %d", len(batches))
	}
}

func TestTotalPagesInitiallyZero(t *testing.T) {
	cfg := config.Default()
	gen := NewGenerator(Institution{}, "", cfg, "L", "", false)

	if gen.TotalPages() != 0 {
		t.Errorf("TotalPages() = %d, want 0 initially", gen.TotalPages())
	}
}

// generateSingleFile necesita filesystem — ese es test de integración (test-go-service.sh)
// El filtro de reportTypes de generate-all: subconjunto, todos y nil
func TestFiltrarFormatsPorReportTypes(t *testing.T) {
	if got := filtrarFormatsPorReportTypes(defaultFormats, []string{"sunat_13_1"}); len(got) != 1 || got[0].ReportType != "sunat_13_1" {
		t.Fatalf("solo sunat_13_1: got %v", got)
	}
	if got := filtrarFormatsPorReportTypes(defaultFormats, []string{"completo", "sunat_13_1"}); len(got) != 2 {
		t.Fatalf("completo + sunat_13_1: got %d formatos", len(got))
	}
	if got := filtrarFormatsPorReportTypes(defaultFormats, nil); len(got) != len(defaultFormats) {
		t.Fatalf("nil = todos: got %d", len(got))
	}
	if got := filtrarFormatsPorReportTypes(defaultFormats, []string{"inexistente"}); len(got) != 0 {
		t.Fatalf("inexistente = vacío: got %d", len(got))
	}
}

// fitCellText: no trunca si cabe; trunca con '...' y cabe en el ancho si no
func TestFitCellText(t *testing.T) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetFont("Arial", "", 7)

	corto := "ABC"
	if got := fitCellText(pdf, corto, 50); got != corto {
		t.Fatalf("cabe → sin truncar, got %q", got)
	}

	largo := strings.Repeat("X", 200)
	got := fitCellText(pdf, largo, 50)
	if !strings.HasSuffix(got, "...") {
		t.Fatalf("debe terminar en '...', got %q", got[len(got)-10:])
	}
	if w := pdf.GetStringWidth(got); w > 50 {
		t.Fatalf("truncado debe caber: %.2fmm > 50mm", w)
	}
}

func TestFormatFechaSunat(t *testing.T) {
	if got := formatFechaSunat("2026-03-07"); got != "07/03/2026" {
		t.Fatalf("got %q", got)
	}
	if got := formatFechaSunat("julio"); got != "julio" {
		t.Fatalf("passthrough: got %q", got)
	}
}

// Tabla 12 SUNAT: códigos de tipo de operación del 13.1
func TestTablaOperacionSunatCode(t *testing.T) {
	casos := map[string]string{
		"venta":        "01",
		"compra":       "02",
		"traslado":     "11",
		"nota":         "99",
		"devolucion":   "06",
		"desconocido":  "99",
	}
	for tipo, want := range casos {
		if got := tablaOperacionSunatCode(tipo); got != want {
			t.Errorf("%s → got %s, want %s", tipo, got, want)
		}
	}
}

// config referenciada por los tests existentes
var _ = config.Default()

// T31: Tabla 12 code derived from the movement (direction/document), not only tipo_operacion
func TestSunatOperationCode(t *testing.T) {
	casos := []struct {
		name string
		m    KardexMovimiento
		want string
	}{
		{"purchase tipo 00 empty op", KardexMovimiento{Asunto: "compra", Fuente: "compra", TipoDocumento: "00"}, "02"},
		{"purchase with catalog-51 op 0101", KardexMovimiento{Asunto: "compra", Fuente: "compra", TipoDocumento: "01", TipoOperacion: "0101"}, "02"},
		{"sale op 01", KardexMovimiento{Asunto: "salida", Fuente: "salida", TipoDocumento: "03", TipoOperacion: "01"}, "01"},
		{"sale empty op", KardexMovimiento{Asunto: "salida", Fuente: "salida", TipoDocumento: "00"}, "01"},
		{"sale credit note", KardexMovimiento{Asunto: "salida", Fuente: "salida", TipoDocumento: "07", TipoOperacion: "01"}, "05"},
		{"purchase credit note", KardexMovimiento{Asunto: "compra", Fuente: "compra", TipoDocumento: "07"}, "06"},
		{"transfer in", KardexMovimiento{Asunto: "ingreso", Fuente: "traslado", TipoDocumento: "TRA"}, "11"},
		{"transfer out", KardexMovimiento{Asunto: "salida", Fuente: "traslado", TipoDocumento: "TRA"}, "11"},
		{"initial inventory", KardexMovimiento{Asunto: "compra", Fuente: "compra", TipoDocumento: "INV"}, "16"},
		{"legacy word op", KardexMovimiento{Asunto: "salida", TipoOperacion: "venta"}, "01"},
		{"inconsistent op 01 on entry", KardexMovimiento{Asunto: "compra", TipoDocumento: "01", TipoOperacion: "01"}, "02"},
	}
	for _, c := range casos {
		if got := sunatOperationCode(c.m); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestOperationLabel(t *testing.T) {
	if got := operationLabel(KardexMovimiento{Asunto: "compra", TipoDocumento: "00"}); got != "02-COMPRA" {
		t.Errorf("purchase: got %q", got)
	}
	if got := operationLabel(KardexMovimiento{Asunto: "salida", TipoDocumento: "03", TipoOperacion: "01"}); got != "01-VENTA" {
		t.Errorf("sale: got %q", got)
	}
}

func sampleInsumos(withMovements bool) []KardexInsumo {
	cant, precio, parcial := 8.0, 12.0, 96.0
	ins := KardexInsumo{
		InsumoDetail: InsumoDetail{Insumo: &InsumoInfo{Denomination: "Pollo Test"}},
		Kardex: KardexData{
			Initial: &KardexInitial{},
			Finish:  &KardexFinish{Cantidad: 8, Precio: 12, Parcial: 96},
		},
	}
	if withMovements {
		ins.Kardex.Movimientos = []KardexMovimiento{{
			Asunto: "compra", Fuente: "compra", TipoDocumento: "00", FechaKardex: "2026-11-20",
			CantidadIngreso: &cant, PrecioIngreso: &precio, ParcialIngreso: &parcial,
			CantidadFinal: &cant, PrecioFinal: &precio, CostoFinal: &parcial,
		}}
	}
	return []KardexInsumo{ins}
}

// T31: the completo report prints the global totals once, without an extra page holding only them
func TestCompletoNoTotalsOnlyPage(t *testing.T) {
	cfg := config.Default()
	gen := NewGenerator(Institution{RazonSocial: "Test", RUC: "1"}, "Histórico completo", cfg, "L", "simple", false)
	trk := tracker.New(60000)
	if _, err := gen.Generate(sampleInsumos(true), "t31-completo", t.TempDir(), "k", trk); err != nil {
		t.Fatal(err)
	}
	if gen.TotalPages() != 1 {
		t.Errorf("TotalPages = %d, want 1 (totals must not take a page of their own)", gen.TotalPages())
	}
}

// T31: generate-all must not hand the 13.1 report insumos whose movements the completo report freed
func TestGenerateAllKeepsMovementsFor13_1(t *testing.T) {
	cfg := config.Default()
	insumos := sampleInsumos(true)
	trk := tracker.New(60000)
	res := GenerateAll(insumos, Institution{RazonSocial: "Test", RUC: "1"}, "Histórico completo", "t31-all", t.TempDir(), "k", trk, cfg, "", "simple", false, nil)
	for _, r := range res {
		if r.Error != "" {
			t.Fatalf("%s: %s", r.ReportType, r.Error)
		}
	}
	if len(insumos[0].Kardex.Movimientos) != 1 {
		t.Errorf("movements consumed by completo: len=%d, want 1", len(insumos[0].Kardex.Movimientos))
	}
}

// sunat13ContentBottom returns the lowest Y reached by the 13.1 block content: the
// table ends with a trailing pdf.Ln(5) spacer that is not content.
func sunat13ContentBottom(pdf *gofpdf.Fpdf) float64 { return pdf.GetY() - 5 }

// assertSunat13InBounds fails when the last drawn content passes the printable bottom
// (maxContentY). With auto page break disabled gofpdf would silently overflow.
func assertSunat13InBounds(t *testing.T, gen *Generator, pdf *gofpdf.Fpdf, label string) {
	t.Helper()
	if bottom, maxY := sunat13ContentBottom(pdf), gen.maxContentY(pdf); bottom > maxY+1e-9 {
		t.Errorf("%s: content bottom %.3f exceeds printable bottom %.3f", label, bottom, maxY)
	}
}

// A 13.1 product block that starts near the page bottom must not spawn near-blank pages:
// at most one page break may happen (the block moves whole to the next page), and no
// content may overflow the printable area.
func TestSunat13NoBlankPagesNearPageBottom(t *testing.T) {
	noMovements := sampleInsumos(false)[0]
	noInitial := sampleInsumos(true)[0]
	noInitial.Kardex.Initial = nil
	noMovementsNoInitial := sampleInsumos(false)[0]
	noMovementsNoInitial.Kardex.Initial = nil
	casos := []struct {
		name   string
		insumo KardexInsumo
	}{
		{"with movements", sampleInsumos(true)[0]},
		// No valid movements: exercises the "Sin comprobantes SUNAT" note guard.
		{"no movements", noMovements},
		// Initial nil: keep-together block has no S. INICIAL row.
		{"no initial", noInitial},
		{"no movements no initial", noMovementsNoInitial},
	}
	cfg := config.Default()
	for _, c := range casos {
		t.Run(c.name, func(t *testing.T) {
			for off := 4.0; off <= 30.0; off += 0.25 {
				gen := NewGenerator(Institution{RazonSocial: "Test", RUC: "1"}, "Periodo", cfg, "P", "simple", false)
				insumo := c.insumo
				pdf := gen.createNewPDF()
				pdf.AddPage()
				_, h := pdf.GetPageSize()
				pdf.SetY(h - off)
				gen.addSUNAT13InsumoTable(pdf, &insumo, 1, 1)
				label := fmt.Sprintf("offset %.2f", off)
				if pdf.PageCount() > 2 {
					t.Errorf("%s: PageCount = %d, want <= 2", label, pdf.PageCount())
				}
				if apb, _ := pdf.GetAutoPageBreak(); !apb {
					t.Errorf("%s: auto page break not restored", label)
				}
				assertSunat13InBounds(t, gen, pdf, label)
			}
		})
	}
}

// A 13.1 product block that fits on the current page must not add any page.
func TestSunat13FitsOnSinglePage(t *testing.T) {
	cfg := config.Default()
	gen := NewGenerator(Institution{RazonSocial: "Test", RUC: "1"}, "Periodo", cfg, "P", "simple", false)
	insumo := sampleInsumos(true)[0]
	pdf := gen.createNewPDF()
	pdf.AddPage()
	gen.addSUNAT13InsumoTable(pdf, &insumo, 1, 1)
	if pdf.PageCount() != 1 {
		t.Errorf("PageCount = %d, want 1", pdf.PageCount())
	}
	assertSunat13InBounds(t, gen, pdf, "fits")
}
