package backendpg

const (
	usersTable       = "users"
	hivesTable       = "hives"
	devicesTable     = "devices"
	hiveConfigsTable = "hive_configs"

	idColumn           = "id"
	emailColumn        = "email"
	passwordHashColumn = "password_hash"
	fullNameColumn     = "full_name"
	createdAtColumn    = "created_at"

	userIDColumn   = "user_id"
	nameColumn     = "name"
	locationColumn = "location"
	isActiveColumn = "is_active"

	serialColumn    = "serial"
	tokenHashColumn = "token_hash"
	typeColumn      = "type"
	hiveIDColumn    = "hive_id"
	statusColumn    = "status"
	lastSeenColumn  = "last_seen_at"

	tempMinCColumn        = "temp_min_c"
	tempMaxCColumn        = "temp_max_c"
	humidityMinPctColumn  = "humidity_min_pct"
	humidityMaxPctColumn  = "humidity_max_pct"
	weightDropKgColumn    = "weight_drop_kg"
	sendIntervalSecColumn = "send_interval_sec"
	updatedAtColumn       = "updated_at"
)
