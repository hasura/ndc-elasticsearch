# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.1.2]

- Fix reported vulnerabilities: update Go to 1.27.5, `golang.org/x/net` to v0.64.0 and the image's `busybox` packages to 1.38.0-r12 or later ([#143](https://github.com/hasura/ndc-elasticsearch/pull/143)).

## [2.1.1]

- Fix relationship lookups when the join key is null on some source rows. An equality lookup whose join key is null matches no documents for that source row, and the other source rows still get their matches, instead of the whole request failing with `field name is null or empty`. A null join key never matches a document, even one whose field is null, so a source row without a key joins to nothing.
- Fix comparisons with a literal `null`, such as `_eq: null` or `_eq: $id` with `$id` set to null, which failed with `field name is null or empty`. `term`, `match` and `match_phrase` with `null` now match documents where the field is missing or null, the same as `is_null`, and their negation matches documents that have a value. `terms` with a list that contains `null` matches the other values or a missing or null field. Every other operator, such as `range` or `prefix`, matches no documents when compared with `null`. A `range` comparison with a null variable also matches no documents instead of failing.
- Fix object and nested fields that are absent, null or an empty array in the document. They are returned as an empty array instead of a single object whose fields are all null.
- Fix queries failing with `Unknown key for a VALUE_NULL in [search_after]` when the `search_after` argument is null. A null `search_after` is now left out of the request, the same as when it is not given. DDN sends null for a null cursor variable and, on projects with a compatibility date of 2025-05-30 or later, for an omitted `searchAfter`, so every query on those projects failed.
- Update `golang.org/x/net` to v0.62.0 and the Go builder image to 1.27.4 ([#140](https://github.com/hasura/ndc-elasticsearch/pull/140)).

## [2.1.0]

- Migrate to NDC Go SDK v2 (`github.com/hasura/ndc-sdk-go/v2` v2.3.2) and NDC spec v0.2: capabilities report `schema.NDCVersion`, aggregate functions are emitted as `custom` definitions, `token_count` is represented as `int32` (the `integer` representation was removed), and foreign keys moved from collections to object types. Adds `Connector.Close`.
- Sort collections, functions and procedures when loading schema.
- Upgrade Go v1.27

## [2.0.0]

- **BREAKING:** Fix NDC object-type name collisions that silently dropped nested fields; nested object types are now fully-qualified (e.g. `products.manufacturer`) instead of bare names. Re-introspect and re-track after upgrading. ([#123](https://github.com/hasura/ndc-elasticsearch/pull/123))

## [1.10.4]

- Fix concurrent-reauth data race on `e.client`. ([#124](https://github.com/hasura/ndc-elasticsearch/pull/124))
- Remove accidental request body logging. ([#125](https://github.com/hasura/ndc-elasticsearch/pull/125))
- Promote key log levels to info and add `retry_query` span. ([#126](https://github.com/hasura/ndc-elasticsearch/pull/126))

## [1.10.3]

- Fix dropped query body on 401 retry — Elasticsearch was receiving an empty body on reauthentication retries, silently returning unfiltered results. ([#118](https://github.com/hasura/ndc-elasticsearch/pull/118))
- Replace raw query body debug logging with payload size to avoid PII exposure in filter values. ([#120](https://github.com/hasura/ndc-elasticsearch/pull/120))

## [1.10.2]

- Fix reported vulnerabilities.

## [1.10.1]

- Improve AND/OR query builder on nested paths.
- Fix reported vulnerabilities.

## [1.10.0]

- Upgrade Go v1.26 and fix reported vulnerabilities.

## [1.9.10]

- Fix reported vulnerabilities.

## [1.9.9]

- Fix reported vulnerabilities.

## [1.9.8]

- Fix reported vulnerabilities.

## [1.9.7]

- Fix reported vulnerabilities.

## [1.9.6]

- Fix reported vulnerabilities.

## [1.9.5]

- handle empty `or` and `and` predicates ([#100](https://github.com/hasura/ndc-elasticsearch/pull/100))

## [1.9.4]

- Prepend correct path to filepaths of user mounted files ([#96](https://github.com/hasura/ndc-elasticsearch/pull/96))

## [1.9.3]

- Add logs to auth ([#94](https://github.com/hasura/ndc-elasticsearch/pull/94))

- Support ca certs when using credentials provider ([#92](https://github.com/hasura/ndc-elasticsearch/pull/92))

- Create a non root user in Docker Image and move app out of root dir ([#91](https://github.com/hasura/ndc-elasticsearch/pull/91))

## [1.9.2]

- Patch for broken release v1.9.1

## [1.9.1]

- Fix nil pointer when using bearer token for auth ([#88](https://github.com/hasura/ndc-elasticsearch/pull/88))

## [1.9.0]

- Add nested filtering support for nested flattened mappings ([#85](https://github.com/hasura/ndc-elasticsearch/pull/85))
- Add nested filtering support for nested mappings ([#86](https://github.com/hasura/ndc-elasticsearch/pull/86))

## [1.8.0]

- Add basic query (no operator) support for unsupported object types ([#83](https://github.com/hasura/ndc-elasticsearch/pull/83))

## [1.7.0]

- Add support for Bearer Token in credentials provider ([#78](https://github.com/hasura/ndc-elasticsearch/pull/78))

## [1.6.0]

- DDN workspace support

## [1.5.2]

- fix `_count` aggregation queries [#74](https://github.com/hasura/ndc-elasticsearch/pull/74)
- add explain to capabilities and upgrade to version v0.1.6 [#73](https://github.com/hasura/ndc-elasticsearch/pull/73)
- re-authenticate when elasticsearch returns a 401 error [#72](https://github.com/hasura/ndc-elasticsearch/pull/72)

## [1.5.1]

- Show error if ELASTICSEARCH_URL is not set when using credentials provider ([#68](https://github.com/hasura/ndc-elasticsearch/pull/68))

## [1.5.0]

- Add support for a credentials provider service ([#65](https://github.com/hasura/ndc-elasticsearch/pull/65))

## [1.4.1]

- Patch for broken release `v1.4.1`

## [1.4.0]

### Changed

- Replace deprecated scalar types Integer, Number with ranged types ([#58](https://github.com/hasura/ndc-elasticsearch/pull/58))

- Go version and dependencies update ([#51](https://github.com/hasura/ndc-elasticsearch/pull/51))

- Update to NDC Spec v0.1.6 ([#51](https://github.com/hasura/ndc-elasticsearch/pull/51))

### Added

- Implement `/query/explain` endpoint ([#57](https://github.com/hasura/ndc-elasticsearch/pull/57))

## [1.3.0]

### Added

- Add support for `search_after` in pagination ([#52](https://github.com/hasura/ndc-elasticsearch/pull/52))

### Changed

- Surface query errors in GraphQL Query response ([#52](https://github.com/hasura/ndc-elasticsearch/pull/52))

## [1.2.0]

### Changed

- Remove Native Queries from feature matrix([#54](https://github.com/hasura/ndc-elasticsearch/pull/54))

### Added

- Add index alias support ([#50](https://github.com/hasura/ndc-elasticsearch/pull/50))

## [1.1.3]

### Changed

- Set query result size to 0 if it is an aggregation query ([#46](https://github.com/hasura/ndc-elasticsearch/pull/46))

### Fixed

- Aggregation functions using subfields ([#46](https://github.com/hasura/ndc-elasticsearch/pull/46))

- Query clauses using subfields ([#44](https://github.com/hasura/ndc-elasticsearch/pull/44))

## [1.1.2]

### Changed

- Added documentation in README about limitations on queries with variables([#37](https://github.com/hasura/ndc-elasticsearch/pull/37))

### Fixed

- Added size correction to quries with variables ([#36](https://github.com/hasura/ndc-elasticsearch/pull/36))

## [1.1.1]

### Fixed

- Sorting not working for fields that enable it via subtypes ([#33](https://github.com/hasura/ndc-elasticsearch/pull/33))

## [1.1.0]

- Add a default query size of 10,000 to all queries ([#31](https://github.com/hasura/ndc-elasticsearch/pull/31))

## [1.0.3]

### Changed

- Added compound scalar types ([#27](https://github.com/hasura/ndc-elasticsearch/pull/27))
- Added support for the range operator ([#29](https://github.com/hasura/ndc-elasticsearch/pull/29))

## [1.0.2]

### Changed

- Set term as the default equality operator across scalar types
- Eliminated \_id as the default uniqueness constraint

## [1.0.1]

### Changed

- Temporarily disabled range operators while waiting on CLI updates

## [1.0.0]

### Added

- Internal plumbing for Elasticsearch Range Queries (support pending engine updates)

## [0.2.0]

### Added

- Support for native queries.
- Support ndc-spec v0.1.4 and aggregate by nested fields.

### Changed

- Configuration structure to be compatible with the latest connector version.

### Fixed

- Use static linking to resolve `glibc` version issues

## [0.1.1]

### Fixed

- Fixed the configuration directory environment variable in the CLI.
- Handled null values for nested fields in the response.

## [0.1.0]

- Initial release of the Hasura connector for Elasticsearch.
