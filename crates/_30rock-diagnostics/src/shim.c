// SPDX-License-Identifier: AGPL-3.0-or-later

/* What Rust has no syntax for: structured exception handling, and reading a C
 * variadic function's arguments. The rest of the diagnostics is lib.rs,
 * which hands both of these the Rust they call.
 *
 * Its names, and crash.c's, begin with thirtyrock: a C name that begins with
 * an underscore, as the crate's _30rock does, is reserved at file scope
 * (C11, 7.1.3), and a name can't begin with a digit. */

#include <stdarg.h>
#include <stdio.h>

#define WIN32_LEAN_AND_MEAN
#include <windows.h>

/* Runs body(context) as an entry point into this project's code. A crash in
 * it goes to crashed, the __except's filter, which reports it and returns
 * EXCEPTION_CONTINUE_SEARCH, so that the crash goes on to whoever handles
 * it, such as Windows Installer for a custom action. */
void thirtyrock_diagnostics_guard(void (*body)(void *), void *context,
				  int (*crashed)(const EXCEPTION_POINTERS *))
{
	__try {
		body(context);
	} __except (crashed(GetExceptionInformation())) {
	}
}

/* sentry-native's logger, a sentry_logger_function_t: formats what the SDK
 * says of itself, and hands the text to the function userdata points to. */
void thirtyrock_diagnostics_logger(int level, const char *message, va_list args, void *userdata)
{
	void (*const *said)(const char *) = userdata;
	char text[1024];

	UNREFERENCED_PARAMETER(level);
	vsnprintf(text, sizeof(text), message, args);
	(*said)(text);
}
