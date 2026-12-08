package domain

type Role string

const (
	RoleCustomer      Role = "CUSTOMER"
	RolePartner       Role = "PARTNER"
	RolePlatformAdmin Role = "PLATFORM_ADMIN"
)

func (r Role) IsValid() bool {
	switch r {
	case RoleCustomer, RolePartner, RolePlatformAdmin:
		return true
	default:
		return false
	}
}

func (r Role) String() string {
	return string(r)
}
