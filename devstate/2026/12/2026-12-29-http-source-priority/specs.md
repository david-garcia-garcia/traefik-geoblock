# Specs
change: http-source-priority
- new core_geoblock_database_http-lookup
- fold core_geoblock_database_source-catalog (MODIFIED Catalog rows are the lookup sources; MODIFIED Merge fills empty keys only; ADDED Source priority)
- fold core_geoblock_database_lookup (MODIFIED Lookup opens enabled catalog rows, Field maps live on the format wrapper)
- fold core_geoblock_database_url-download (MODIFIED databaseType and archive describe the file; MODIFIED Shared directory is required when a bound URL is set)
