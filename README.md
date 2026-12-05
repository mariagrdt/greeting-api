# greeting-api

## Table of contents
- [Description](#description)
- [Instructions](#instructions)
- [Usage](#usage)
- [Technical Choices](#technical-choices)
- [Project Architecture](#project-architecture)
- [Limits & Next Steps](#limits--next-steps)
- [Resources](#resources)

## Description

A small HTTP service written in Go: a client sends a `GET` request to `/hello` with a first name and a last name, and the server answers with a greeting, or a `400` error if one is missing.

It is built for the Wiremind technical test: the service is containerized and deployed on a GKE cluster, reachable over plain HTTP on a public IP.

## Instructions
 