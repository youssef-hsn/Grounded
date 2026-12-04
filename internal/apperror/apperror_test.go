package apperror_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/youssef-hsn/Grounded/internal/apperror"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name    string
		kind    apperror.Kind
		message string
	}{
		{"internal", apperror.Internal, "internal failure"},
		{"not found", apperror.NotFound, "device not found"},
		{"invalid", apperror.Invalid, "validation failed"},
		{"conflict", apperror.Conflict, "name already exists"},
		{"unauthorized", apperror.Unauthorized, "missing credentials"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := apperror.New(tt.kind, tt.message)

			if err.Kind != tt.kind {
				t.Errorf("Kind = %v, want %v", err.Kind, tt.kind)
			}
			if err.Message != tt.message {
				t.Errorf("Message = %q, want %q", err.Message, tt.message)
			}
			if err.Fields != nil {
				t.Errorf("Fields = %v, want nil", err.Fields)
			}
			if got := err.Unwrap(); got != nil {
				t.Errorf("Unwrap() = %v, want nil", got)
			}
			if got := err.Error(); got != tt.message {
				t.Errorf("Error() = %q, want %q", got, tt.message)
			}
		})
	}
}

func TestWrap(t *testing.T) {
	tests := []struct {
		name    string
		kind    apperror.Kind
		message string
		cause   error
	}{
		{"internal", apperror.Internal, "query failed", errors.New("connection refused")},
		{"not found", apperror.NotFound, "device lookup failed", errors.New("no rows in result set")},
		{"invalid", apperror.Invalid, "bad payload", errors.New("unexpected EOF")},
		{"conflict", apperror.Conflict, "duplicate name", errors.New("unique violation")},
		{"unauthorized", apperror.Unauthorized, "token check failed", errors.New("token expired")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := apperror.Wrap(tt.kind, tt.message, tt.cause)

			if err.Kind != tt.kind {
				t.Errorf("Kind = %v, want %v", err.Kind, tt.kind)
			}
			if err.Message != tt.message {
				t.Errorf("Message = %q, want %q", err.Message, tt.message)
			}
			if got := err.Unwrap(); got != tt.cause {
				t.Errorf("Unwrap() = %v, want %v", got, tt.cause)
			}

			want := tt.message + ": " + tt.cause.Error()
			if got := err.Error(); got != want {
				t.Errorf("Error() = %q, want %q", got, want)
			}
		})
	}
}

func TestError_String(t *testing.T) {
	tests := []struct {
		name string
		err  *apperror.Error
		want string
	}{
		{
			name: "without cause",
			err:  apperror.New(apperror.NotFound, "device not found"),
			want: "device not found",
		},
		{
			name: "with cause",
			err:  apperror.Wrap(apperror.Internal, "query failed", errors.New("timeout")),
			want: "query failed: timeout",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUnwrap(t *testing.T) {
	t.Run("returns nil when constructed via New", func(t *testing.T) {
		err := apperror.New(apperror.Invalid, "bad input")
		if got := err.Unwrap(); got != nil {
			t.Errorf("Unwrap() = %v, want nil", got)
		}
	})

	t.Run("returns cause when constructed via Wrap", func(t *testing.T) {
		cause := errors.New("boom")
		err := apperror.Wrap(apperror.Internal, "failed", cause)
		if got := err.Unwrap(); got != cause {
			t.Errorf("Unwrap() = %v, want %v", got, cause)
		}
	})
}

func TestErrorsAs_RecoversThroughWrappedChain(t *testing.T) {
	sentinel := errors.New("connection refused")
	appErr := apperror.Wrap(apperror.Internal, "query failed", sentinel)
	wrapped := fmt.Errorf("repository.Create: %w", appErr)

	var target *apperror.Error
	if !errors.As(wrapped, &target) {
		t.Fatalf("errors.As(wrapped, &target) = false, want true")
	}
	if target != appErr {
		t.Errorf("recovered *apperror.Error = %v, want %v", target, appErr)
	}
	if target.Kind != apperror.Internal {
		t.Errorf("recovered Kind = %v, want %v", target.Kind, apperror.Internal)
	}
	if target.Error() != "query failed: connection refused" {
		t.Errorf("recovered Error() = %q, want %q", target.Error(), "query failed: connection refused")
	}
}

func TestErrorsIs_MatchesSentinelThroughWrappedChain(t *testing.T) {
	sentinel := errors.New("connection refused")
	appErr := apperror.Wrap(apperror.Internal, "query failed", sentinel)
	wrapped := fmt.Errorf("repository.Create: %w", appErr)

	if !errors.Is(wrapped, sentinel) {
		t.Errorf("errors.Is(wrapped, sentinel) = false, want true")
	}
}

func TestKindZeroValue(t *testing.T) {
	var k apperror.Kind
	if k != apperror.Internal {
		t.Errorf("zero value Kind = %v, want Internal (%v)", k, apperror.Internal)
	}

	var e apperror.Error
	if e.Kind != apperror.Internal {
		t.Errorf("zero value Error.Kind = %v, want Internal (%v)", e.Kind, apperror.Internal)
	}
}

func TestWithFields(t *testing.T) {
	t.Run("attaches fields and returns same error for chaining", func(t *testing.T) {
		err := apperror.New(apperror.Invalid, "validation failed")
		got := err.WithFields(
			apperror.FieldError{Field: "name", Message: "required"},
			apperror.FieldError{Field: "email", Message: "invalid format"},
		)

		if got != err {
			t.Errorf("WithFields did not return the same *Error for chaining")
		}
		want := []apperror.FieldError{
			{Field: "name", Message: "required"},
			{Field: "email", Message: "invalid format"},
		}
		if len(err.Fields) != len(want) {
			t.Fatalf("Fields = %v, want %v", err.Fields, want)
		}
		for i := range want {
			if err.Fields[i] != want[i] {
				t.Errorf("Fields[%d] = %v, want %v", i, err.Fields[i], want[i])
			}
		}
	})

	t.Run("accumulates across multiple calls", func(t *testing.T) {
		err := apperror.New(apperror.Invalid, "validation failed").
			WithFields(apperror.FieldError{Field: "name", Message: "required"}).
			WithFields(apperror.FieldError{Field: "email", Message: "invalid format"})

		if len(err.Fields) != 2 {
			t.Fatalf("len(Fields) = %d, want 2", len(err.Fields))
		}
	})

	t.Run("no-op call leaves fields nil", func(t *testing.T) {
		err := apperror.New(apperror.Invalid, "validation failed").WithFields()
		if err.Fields != nil {
			t.Errorf("Fields = %v, want nil", err.Fields)
		}
	})
}
