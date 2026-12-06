# gomobile bindings are called through JNI by name.
-keep class go.** { *; }
-keep class app.rxssh.go.** { *; }

# Terminal bridge methods are called from JavaScript.
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}

# kotlinx.serialization: keep generated serializers of our models.
-keepclassmembers @kotlinx.serialization.Serializable class app.rxssh.** {
    *** Companion;
    kotlinx.serialization.KSerializer serializer(...);
}
-keep,includedescriptorclasses class app.rxssh.**$$serializer { *; }
