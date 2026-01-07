Experimenting with claude Opus 4.5 to generate an in-memory S3 library for testing. I've
run out of tokens for now and can't stomach shelling out for a MAX plan, but in the future:

- Ask it to continue on it's near-100% code coverage adventure
- Implement additional features, at least conditional writes
- Add some higher-level exported test helpers
- Implement a simple example S3-backed application using the library
    - Something silly like snapshot uploading and restoring maybe
- Run the application against real S3 to confirm there aren't any rough edges
