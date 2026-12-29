# Source (chat, translated from Spanish)

The initial copy of the databases to the temp directory takes long when the BIN is very large. Is there a
knob to say we do not want the copy, and to work with the file where it is?

Follow-up: add the `localCopy` knob (per `databaseSources` row, default `true`; `false` opens the dated BIN
where it is, at startup and on updates).
