package users

import usersv1 "github.com/optikklabs/proto/gen/go/optikk/query/users/v1"

func toProtoUser(u UserResponse) *usersv1.UserResponse {
	return &usersv1.UserResponse{
		Id:          u.ID,
		Email:       u.Email,
		Name:        u.Name,
		Active:      u.Active,
		CreatedAtMs: u.CreatedAtMs,
		TenantId:    u.TenantID,
		Role:        u.Role,
	}
}
