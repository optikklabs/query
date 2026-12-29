package grpcerr

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	types "github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

const errDomain = "optikk.in"

type requestIDKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func Status(ctx context.Context, code codes.Code, reason, msg string) error {
	st := status.New(code, msg)
	info := &errdetails.ErrorInfo{
		Reason: reason,
		Domain: errDomain,
	}
	if reqID := RequestIDFrom(ctx); reqID != "" {
		info.Metadata = map[string]string{"request_id": reqID}
	}
	detailed, err := st.WithDetails(info)
	if err != nil {
		return st.Err()
	}
	return detailed.Err()
}

func FromService(ctx context.Context, err error, failMsg string) error {
	if errors.Is(err, errorcode.ErrQueryBudgetExceeded) {
		return Status(ctx, codes.ResourceExhausted, errorcode.QueryBudgetExceeded,
			"query exceeded its execution budget; narrow the time range or filters")
	}
	var (
		nf errorcode.NotFoundError
		cf errorcode.ConflictError
		ve errorcode.ValidationError
		ua errorcode.UnauthorizedError
		te errorcode.TrialExpiredError
		rl errorcode.RateLimitedError
	)
	switch {
	case errors.As(err, &nf):
		return Status(ctx, codes.NotFound, errorcode.NotFound, nf.Msg)
	case errors.As(err, &cf):
		return Status(ctx, codes.AlreadyExists, errorcode.Conflict, cf.Msg)
	case errors.As(err, &ve):
		return Status(ctx, codes.InvalidArgument, errorcode.Validation, ve.Msg)
	case errors.As(err, &ua):
		return Status(ctx, codes.Unauthenticated, errorcode.Unauthorized, ua.Msg)
	case errors.As(err, &te):
		return Status(ctx, codes.FailedPrecondition, errorcode.TrialExpired, te.Msg)
	case errors.As(err, &rl):
		return Status(ctx, codes.ResourceExhausted, errorcode.RateLimited, rl.Msg)
	default:
		slog.ErrorContext(ctx, "grpc request error",
			slog.String("code", errorcode.Internal),
			slog.String("msg", failMsg),
			slog.String("request_id", RequestIDFrom(ctx)),
			slog.Any("error", err),
		)
		return Status(ctx, codes.Internal, errorcode.Internal, failMsg)
	}
}

func InvalidArgument(ctx context.Context, msg string) error {
	return Status(ctx, codes.InvalidArgument, errorcode.Validation, msg)
}

func RequireAdmin(ctx context.Context) error {
	if types.TenantFrom(ctx).UserRole != "admin" {
		return Status(ctx, codes.PermissionDenied, errorcode.Forbidden, "Only tenant admins can manage this resource")
	}
	return nil
}
