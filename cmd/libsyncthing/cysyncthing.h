/*
 * Copyright (C) 2026 The CyLink Authors.
 *
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this file,
 * You can obtain one at https://mozilla.org/MPL/2.0/.
 *
 * cysyncthing: Syncthing (CyLink build) as a shared library. ABI version 1.
 *
 * One Syncthing per process. Strings returned through char** and by cyst_version() are allocated
 * by the library and released with cyst_free(). All functions are thread-safe; reads and writes on
 * one connection may run concurrently on two threads.
 */
#ifndef CYSYNCTHING_H
#define CYSYNCTHING_H

#ifdef __cplusplus
extern "C" {
#endif

/* Results */
#define CYST_TIMEOUT (-1)
#define CYST_ERROR (-2)

/* Connection kinds for cyst_dial */
#define CYST_DIAL_API 1    /* REST API: HTTP/1.1 as over TCP, X-API-Key required */
#define CYST_DIAL_BRIDGE 2 /* CyLink bridge protocol (lib/cylinkbridge), AUTH with the token first */
#define CYST_DIAL_LOG 3    /* Syncthing's log, one formatted line per record (read only) */

/* States returned by cyst_state */
#define CYST_STOPPED 0
#define CYST_RUNNING 1
#define CYST_EXITED 2 /* exited by itself; exitCode is Syncthing's exit status */

int cyst_abi_version(void);
char *cyst_version(void);
void cyst_free(void *p);

/* Creates cert.pem, key.pem and config.xml in home when missing; returns the Device ID. 0 or -2. */
int cyst_generate(char *home, char **deviceId, char **error);

/* Starts Syncthing. options is JSON: {"home": required, "apiKey", "bridgeToken", "logFile",
 * "logLevel": "DEBUG"|"INFO"|"WARN"|"ERROR"}. Returns once the services start (the API answers
 * shortly after: cyst_dial waits for it). 0 or -2. */
int cyst_start(char *options, char **error);
/* Stops Syncthing, waiting up to timeoutMs (negative: forever). 0 or -1. */
int cyst_stop(int timeoutMs);
int cyst_state(int *exitCode, char **error);

/* In-memory connections. timeoutMs < 0 waits forever. */
long long cyst_dial(int kind, int timeoutMs, char **error); /* handle > 0, -1 or -2 */
int cyst_read(long long handle, void *buffer, int capacity, int timeoutMs); /* > 0, 0 = end, -1, -2 */
int cyst_write(long long handle, void *data, int length, int timeoutMs);    /* 0, -1, -2 */
void cyst_shutdown(long long handle); /* aborts pending calls; the handle stays valid */
void cyst_close(long long handle);

#ifdef __cplusplus
}
#endif

#endif
