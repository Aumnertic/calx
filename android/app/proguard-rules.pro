# Keep Kotlin data models & Calx sleep engine intact for debugging stack traces.
-keepattributes SourceFile,LineNumberTable
-keep class com.aumnertic.calx.data.** { *; }
-keep class com.aumnertic.calx.sleep.** { *; }
