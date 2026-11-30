# The Go core is reached through JNI: the native library looks classes and
# methods up by name, so nothing of the gomobile runtime or the generated
# bindings may be renamed or removed.
-keep class go.** { *; }
-keep class ankideutsch.** { *; }

# AnkiDroid's API library (a thin ContentProvider wrapper).
-keep class com.ichi2.anki.** { *; }
