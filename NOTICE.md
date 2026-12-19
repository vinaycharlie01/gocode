# Notices

GoCode ports the behavior, constants and tests of Visual Studio Code - Open Source ("Code - OSS"), Copyright (c) Microsoft Corporation, MIT License. Each Go file names the upstream file it follows. The upstream source is read from a checkout of the `1.151.0` tag and is not redistributed in this repository.

The port's working method (pinned upstream checkout, a Units ledger generated from the upstream tree, the extension host seam over `PersistentProtocol` and `rpcProtocol`, proxy ids generated from `extHost.protocol.ts`) follows RSCode (`rokartur/rscode`, Apache License 2.0). No RSCode code is copied: GoCode's tools and code are written in Go from the upstream sources.

Third-party Go modules and their licenses are listed in `port/dependencies.md`.

`.claude/rules/ecc` holds rule files copied unchanged from ECC (`affaan-m/ECC`, MIT License); its license is beside them.
