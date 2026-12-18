package analytics

import (
	"testing"
	"time"
)

func f64(v float64) *float64 { return &v }

func testConfig() Config {
	return Config{
		HiveID:          "hive-1",
		TempMinC:        30,
		TempMaxC:        36,
		HumidityMinPct:  50,
		HumidityMaxPct:  80,
		WeightDropKg:    2,
		SendIntervalSec: 300,
	}
}

func TestEvaluate_AllNormal(t *testing.T) {
	r := Reading{Ts: time.Now(), TemperatureC: f64(34), HumidityPct: f64(65), WeightKg: f64(30)}
	if alerts := Evaluate(r, testConfig(), f64(30.1)); len(alerts) != 0 {
		t.Fatalf("expected no alerts, got %+v", alerts)
	}
}

func TestEvaluate_TemperatureHigh(t *testing.T) {
	r := Reading{TemperatureC: f64(37)}
	alerts := Evaluate(r, testConfig(), nil)
	if len(alerts) != 1 || alerts[0].Type != AlertTempOutOfRange || alerts[0].Severity != SeverityWarning {
		t.Fatalf("unexpected alerts: %+v", alerts)
	}
}

func TestEvaluate_TemperatureCritical(t *testing.T) {
	r := Reading{TemperatureC: f64(40)}
	alerts := Evaluate(r, testConfig(), nil)
	if len(alerts) != 1 || alerts[0].Severity != SeverityCritical {
		t.Fatalf("expected critical alert, got %+v", alerts)
	}
}

func TestEvaluate_TemperatureLow(t *testing.T) {
	r := Reading{TemperatureC: f64(28)}
	alerts := Evaluate(r, testConfig(), nil)
	if len(alerts) != 1 || alerts[0].Type != AlertTempOutOfRange {
		t.Fatalf("unexpected alerts: %+v", alerts)
	}
	r.TemperatureC = f64(25)
	alerts = Evaluate(r, testConfig(), nil)
	if len(alerts) != 1 || alerts[0].Severity != SeverityCritical {
		t.Fatalf("expected critical, got %+v", alerts)
	}
}

func TestEvaluate_HumidityOutOfRange(t *testing.T) {
	r := Reading{HumidityPct: f64(90)}
	alerts := Evaluate(r, testConfig(), nil)
	if len(alerts) != 1 || alerts[0].Type != AlertHumidityOutOfRange || alerts[0].Severity != SeverityCritical {
		t.Fatalf("unexpected alerts: %+v", alerts)
	}

	r.HumidityPct = f64(75)
	if alerts := Evaluate(r, testConfig(), nil); len(alerts) != 0 {
		t.Fatalf("expected no alerts, got %+v", alerts)
	}
}

func TestEvaluate_WeightDrop(t *testing.T) {

	r := Reading{WeightKg: f64(27)}
	alerts := Evaluate(r, testConfig(), f64(30))
	if len(alerts) != 1 || alerts[0].Type != AlertWeightDrop {
		t.Fatalf("expected weight_drop alert, got %+v", alerts)
	}

	r.WeightKg = f64(28.5)
	if alerts := Evaluate(r, testConfig(), f64(30)); len(alerts) != 0 {
		t.Fatalf("expected no alerts, got %+v", alerts)
	}

	r.WeightKg = f64(1)
	if alerts := Evaluate(r, testConfig(), nil); len(alerts) != 0 {
		t.Fatalf("expected no alerts without prev weight, got %+v", alerts)
	}

	r.WeightKg = f64(35)
	if alerts := Evaluate(r, testConfig(), f64(30)); len(alerts) != 0 {
		t.Fatalf("expected no alerts on weight gain, got %+v", alerts)
	}
}

func TestEvaluate_MissingSensors(t *testing.T) {

	r := Reading{Ts: time.Now()}
	if alerts := Evaluate(r, testConfig(), f64(30)); len(alerts) != 0 {
		t.Fatalf("expected no alerts for empty reading, got %+v", alerts)
	}
}

func TestEvaluate_MultipleAlerts(t *testing.T) {
	r := Reading{TemperatureC: f64(40), HumidityPct: f64(10), WeightKg: f64(20)}
	alerts := Evaluate(r, testConfig(), f64(30))
	if len(alerts) != 3 {
		t.Fatalf("expected 3 alerts, got %d: %+v", len(alerts), alerts)
	}
}
