# ==============================================================================
# General Attributes & Debugging Info
# ==============================================================================
-keepattributes *Annotation*,Signature,InnerClasses,EnclosingMethod
-keepattributes SourceFile,LineNumberTable
-renamesourcefileattribute SourceFile

# ==============================================================================
# Android WebKit / JavaScriptInterface (Desktop PWA Native Shell Bridge)
# ==============================================================================
-keepattributes JavascriptInterface
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}

# ==============================================================================
# kotlinx.serialization (Persisted Gateway Profiles)
# ==============================================================================
-keep class com.antigravity.mobile.data.** { *; }
-keep @kotlinx.serialization.Serializable class * { *; }
-keepclassmembers class * {
    public static final ** Companion;
}
-keepnames class *$$serializer { *; }
-keepclassmembers class *$$serializer {
    public static final *** INSTANCE;
}

# ==============================================================================
# ZXing Android Embedded (QR Code Scanner)
# ==============================================================================
-keep class com.journeyapps.barcodescanner.** { *; }
-dontwarn com.journeyapps.barcodescanner.**
-keep class com.google.zxing.** { *; }
-dontwarn com.google.zxing.**

# ==============================================================================
# Strip verbose/debug android.util.Log calls in Release builds
# ==============================================================================
-assumenosideeffects class android.util.Log {
    public static int v(...);
    public static int d(...);
}
