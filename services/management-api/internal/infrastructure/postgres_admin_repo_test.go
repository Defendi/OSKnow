package infrastructure

import (
	"testing"

	"github.com/osknow/osknow/services/management-api/internal/domain"
)

func TestComputeImportBatchStatus(t *testing.T) {
	cases := []struct {
		name     string
		statuses []string
		want     string
	}{
		{
			name:     "ao menos um pendente resulta em processando",
			statuses: []string{domain.ImportStatusCompleted, domain.ImportStatusPending},
			want:     domain.ImportStatusProcessing,
		},
		{
			name:     "ao menos um processando resulta em processando",
			statuses: []string{domain.ImportStatusCancelled, domain.ImportStatusProcessing},
			want:     domain.ImportStatusProcessing,
		},
		{
			name:     "todos concluidos",
			statuses: []string{domain.ImportStatusCompleted, domain.ImportStatusCompleted},
			want:     domain.ImportStatusCompleted,
		},
		{
			name:     "todos erro",
			statuses: []string{domain.ImportStatusError, domain.ImportStatusError},
			want:     domain.ImportStatusError,
		},
		{
			name:     "todos cancelados",
			statuses: []string{domain.ImportStatusCancelled, domain.ImportStatusCancelled},
			want:     domain.ImportStatusCancelled,
		},
		{
			name:     "misto concluido e cancelado",
			statuses: []string{domain.ImportStatusCompleted, domain.ImportStatusCancelled},
			want:     domain.ImportBatchStatusCompletedWithErrors,
		},
		{
			name:     "misto concluido e erro",
			statuses: []string{domain.ImportStatusCompleted, domain.ImportStatusError},
			want:     domain.ImportBatchStatusCompletedWithErrors,
		},
		{
			name:     "misto erro e cancelado",
			statuses: []string{domain.ImportStatusError, domain.ImportStatusCancelled},
			want:     domain.ImportBatchStatusCompletedWithErrors,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := computeImportBatchStatus(tc.statuses)
			if got != tc.want {
				t.Fatalf("computeImportBatchStatus(%v) = %q, esperava %q", tc.statuses, got, tc.want)
			}
		})
	}
}
