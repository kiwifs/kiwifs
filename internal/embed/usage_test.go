package embed

import (
	"context"
	"testing"
)

func TestReportUsageWithoutUsageIsNoop(t *testing.T) {
	ReportUsage(context.Background(), 5)
}

func TestReportUsageAccumulates(t *testing.T) {
	var u Usage
	ctx := WithUsage(context.Background(), &u)
	if _, ok := u.InputTokens(); ok {
		t.Fatal("usage reported before any call")
	}
	ReportUsage(ctx, 3)
	ReportUsage(ctx, 4)
	if n, ok := u.InputTokens(); n != 7 || !ok {
		t.Fatalf("InputTokens() = %d, %v; want 7, true", n, ok)
	}
}

func TestReportUsageZeroIsStillReported(t *testing.T) {
	var u Usage
	ReportUsage(WithUsage(context.Background(), &u), 0)
	if n, ok := u.InputTokens(); n != 0 || !ok {
		t.Fatalf("InputTokens() = %d, %v; want 0, true", n, ok)
	}
}
