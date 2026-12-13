package config

// DatabaseConfig is database.yml. Env override example: DATABASE_MAIN_PASSWORD=secret.
type DatabaseConfig struct {
	Main Database
}

// Database is one Postgres connection (database.main.*).
type Database struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Username string `mapstructure:"username"`
	Password string `mapstructure:"password"`
	Dbname   string `mapstructure:"dbname"`
	Schema   string `mapstructure:"schema"`
	SSLMode  string `mapstructure:"sslMode"`
	// LogLevel is the GORM log level: silent | error | warn | info.
	LogLevel string `mapstructure:"logLevel"`
	// AutoMigrate applies pending golang-migrate files when the server starts.
	AutoMigrate bool `mapstructure:"autoMigrate"`
}
