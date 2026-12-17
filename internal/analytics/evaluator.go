package analytics

import (
	"fmt"
	"time"
)

type Config struct {
	HiveID          string
	TempMinC        float64
	TempMaxC        float64
	HumidityMinPct  float64
	HumidityMaxPct  float64
	WeightDropKg    float64
	SendIntervalSec int
}

type Reading struct {
	Ts           time.Time
	TemperatureC *float64
	HumidityPct  *float64
	WeightKg     *float64
}

type AlertDraft struct {
	Type     string
	Severity string
	Message  string
}

const (
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

const (
	AlertTempOutOfRange     = "temp_out_of_range"
	AlertHumidityOutOfRange = "humidity_out_of_range"
	AlertWeightDrop         = "weight_drop"
)

const criticalMargin = 2.0

func Evaluate(r Reading, cfg Config, prevWeightKg *float64) []AlertDraft {
	var alerts []AlertDraft

	if r.TemperatureC != nil {
		t := *r.TemperatureC
		switch {
		case t < cfg.TempMinC-criticalMargin || t > cfg.TempMaxC+criticalMargin:
			alerts = append(alerts, AlertDraft{
				Type:     AlertTempOutOfRange,
				Severity: SeverityCritical,
				Message:  fmt.Sprintf("критическая температура в расплодной зоне: %.1f°C (норма %.1f–%.1f°C)", t, cfg.TempMinC, cfg.TempMaxC),
			})
		case t < cfg.TempMinC || t > cfg.TempMaxC:
			alerts = append(alerts, AlertDraft{
				Type:     AlertTempOutOfRange,
				Severity: SeverityWarning,
				Message:  fmt.Sprintf("температура вне нормы: %.1f°C (норма %.1f–%.1f°C)", t, cfg.TempMinC, cfg.TempMaxC),
			})
		}
	}

	if r.HumidityPct != nil {
		h := *r.HumidityPct
		switch {
		case h < cfg.HumidityMinPct-criticalMargin || h > cfg.HumidityMaxPct+criticalMargin:
			alerts = append(alerts, AlertDraft{
				Type:     AlertHumidityOutOfRange,
				Severity: SeverityCritical,
				Message:  fmt.Sprintf("критическая влажность: %.1f%% (норма %.1f–%.1f%%)", h, cfg.HumidityMinPct, cfg.HumidityMaxPct),
			})
		case h < cfg.HumidityMinPct || h > cfg.HumidityMaxPct:
			alerts = append(alerts, AlertDraft{
				Type:     AlertHumidityOutOfRange,
				Severity: SeverityWarning,
				Message:  fmt.Sprintf("влажность вне нормы: %.1f%% (норма %.1f–%.1f%%)", h, cfg.HumidityMinPct, cfg.HumidityMaxPct),
			})
		}
	}

	if r.WeightKg != nil && prevWeightKg != nil {
		drop := *prevWeightKg - *r.WeightKg
		if drop > cfg.WeightDropKg {
			alerts = append(alerts, AlertDraft{
				Type:     AlertWeightDrop,
				Severity: SeverityWarning,
				Message:  fmt.Sprintf("резкий спад веса улья на %.2f кг (порог %.2f кг) — возможна подготовка к роению", drop, cfg.WeightDropKg),
			})
		}
	}

	return alerts
}
