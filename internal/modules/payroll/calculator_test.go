package payroll

import "testing"

func TestCalculateIndonesiaPayroll(t *testing.T) {
	t.Run("standard monthly salary with BPJS caps and PPh 21 TER", func(t *testing.T) {
		calc := CalculateIndonesiaPayroll(20_000_000, 0, "TK/0", false, 24)
		if calc.BPJSKesEmployee != 120_000 {
			t.Fatalf("expected BPJS Kes 120000 (1%% of 12M cap), got %.0f", calc.BPJSKesEmployee)
		}
		// JHT 2% of 20M = 400,000 + JP 1% of 10,042,300 = 100,423 -> 500,423
		if calc.BPJSTKEmployee != 500_423 {
			t.Fatalf("expected BPJS TK 500423, got %.0f", calc.BPJSTKEmployee)
		}
		if calc.PPh21Tax != 2_000_000 {
			t.Fatalf("expected PPh 21 2000000 (10%% TER Cat A), got %.0f", calc.PPh21Tax)
		}
		wantNet := 20_000_000 - (120_000 + 500_423 + 2_000_000)
		if calc.NetPay != float64(wantNet) {
			t.Fatalf("expected NetPay %d, got %.0f", wantNet, calc.NetPay)
		}
	})

	t.Run("prorated THR for 6 months tenure", func(t *testing.T) {
		calc := CalculateIndonesiaPayroll(12_000_000, 0, "K/1", true, 6)
		if calc.THRAmount != 6_000_000 {
			t.Fatalf("expected prorated THR 6000000, got %.0f", calc.THRAmount)
		}
		if calc.GrossPay != 18_000_000 {
			t.Fatalf("expected gross 18000000, got %.0f", calc.GrossPay)
		}
	})
}
