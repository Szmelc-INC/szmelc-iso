# Glossary

> Words used in this manual.

| Word | Meaning |
|------|---------|
| base | the distribution the image is built from and logs in to |
| builder | what turns packages into an image: native or universal |
| executor | where the build runs: the host, or podman |
| finding | one result of validation, red or yellow |
| hook | your shell script at a fixed point of the build |
| layer | another distribution grafted onto the base |
| live system | a system running from the medium, with changes in RAM |
| overlay | the project directory whose files `[[files]]` maps into the image |
| plan | the ordered list of steps a config compiles to |
| project | a directory with `szmelc.toml` or `config.d/` |
| snapshot | an image made from an installed system |
| strata | a complete system kept in `/strata/<name>` |
