#!/bin/bash
# Script to create multiple databases for each service
# Runs on PostgreSQL container initialization

set -e

# Function to create database if not exists
create_database() {
    local db_name=$1
    echo "Creating database: $db_name"
    psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<-EOSQL
        SELECT 'CREATE DATABASE $db_name'
        WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = '$db_name')\gexec
EOSQL
}

# Create databases for each service
create_database "auth_service"
create_database "user_service"
create_database "driver_service"
create_database "ride_service"
create_database "location_service"
create_database "payment_service"
create_database "notification_service"
create_database "rating_service"
create_database "kratos"
create_database "hydra"

# Enable extensions for each database
for db in auth_service user_service driver_service ride_service location_service payment_service notification_service rating_service kratos hydra; do
    echo "Enabling extensions for $db"
    psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$db" <<-EOSQL
        CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
        CREATE EXTENSION IF NOT EXISTS "pgcrypto";
        CREATE EXTENSION IF NOT EXISTS "postgis";
EOSQL
done

echo "All databases created and extensions enabled"