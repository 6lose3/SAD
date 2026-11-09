ARG POSTGRES_VERSION=17-alpine
FROM postgres:${POSTGRES_VERSION}

COPY init.sql /docker-entrypoint-initdb.d/001-schema.sql
