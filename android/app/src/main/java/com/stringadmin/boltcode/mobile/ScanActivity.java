package com.stringadmin.boltcode.mobile;

import android.Manifest;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.hardware.Camera;
import android.os.Bundle;
import android.os.SystemClock;
import android.view.Gravity;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.Window;
import android.widget.FrameLayout;
import android.widget.Toast;
import android.widget.TextView;

import com.google.zxing.BinaryBitmap;
import com.google.zxing.PlanarYUVLuminanceSource;
import com.google.zxing.ReaderException;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;

@SuppressWarnings("deprecation")
public final class ScanActivity extends Activity implements SurfaceHolder.Callback {
    private Camera camera;
    private SurfaceHolder surface;
    private long nextFrame;
    private boolean active;
    private boolean complete;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        requestWindowFeature(Window.FEATURE_NO_TITLE);
        FrameLayout layout = new FrameLayout(this);
        layout.setBackgroundColor(Color.BLACK);
        SurfaceView preview = new SurfaceView(this);
        layout.addView(preview);
        preview.getHolder().addCallback(this);
        TextView hint = new TextView(this);
        hint.setText("对准桌面 BoltCode 的配对二维码");
        hint.setTextSize(16);
        hint.setTextColor(Color.WHITE);
        hint.setBackgroundColor(0xB0000000);
        hint.setGravity(Gravity.CENTER);
        FrameLayout.LayoutParams docking = new FrameLayout.LayoutParams(-1, 120, Gravity.BOTTOM);
        layout.addView(hint, docking);
        setContentView(layout);
        if (checkSelfPermission(Manifest.permission.CAMERA) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{ Manifest.permission.CAMERA }, 1);
        }
    }

    @Override public void onResume() {
        super.onResume();
        active = true;
        startPreview();
    }

    @Override public void onPause() {
        active = false;
        releaseCamera();
        super.onPause();
    }

    @Override public void onRequestPermissionsResult(int request, String[] names, int[] results) {
        super.onRequestPermissionsResult(request, names, results);
        if (results.length == 0 || results[0] != PackageManager.PERMISSION_GRANTED) {
            failure("也可以从桌面复制配对码");
        } else startPreview();
    }

    @Override public void surfaceCreated(SurfaceHolder holder) { surface = holder; startPreview(); }
    @Override public void surfaceChanged(SurfaceHolder holder, int format, int width, int height) { startPreview(); }
    @Override public void surfaceDestroyed(SurfaceHolder holder) { surface = null; releaseCamera(); }

    private void startPreview() {
        if (!active || surface == null || camera != null || checkSelfPermission(Manifest.permission.CAMERA) != PackageManager.PERMISSION_GRANTED) return;
        try {
            camera = Camera.open();
            Camera.Parameters parameters = camera.getParameters();
            if (parameters.getSupportedFocusModes().contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE)) {
                parameters.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE);
                camera.setParameters(parameters);
            }
            camera.setDisplayOrientation(90);
            camera.setPreviewDisplay(surface);
            Camera.Size size = camera.getParameters().getPreviewSize();
            camera.setPreviewCallback((data, source) -> scanFrame(data, size.width, size.height));
            camera.startPreview();
        } catch (Exception e) {
            releaseCamera();
            failure("无法打开相机，请粘贴配对码");
        }
    }

    private void scanFrame(byte[] data, int width, int height) {
        long now = SystemClock.elapsedRealtime();
        if (complete || now < nextFrame) return;
        nextFrame = now + 240;
        try {
            PlanarYUVLuminanceSource source = new PlanarYUVLuminanceSource(data, width, height, 0, 0, width, height, false);
            String text = new QRCodeReader().decode(new BinaryBitmap(new HybridBinarizer(source))).getText();
            if (!text.startsWith("boltcode:v1:")) return;
            complete = true;
            setResult(RESULT_OK, new Intent().putExtra("code", text));
            finish();
        } catch (ReaderException ignored) { }
    }

    private void failure(String text) {
        Toast.makeText(this, text, Toast.LENGTH_SHORT).show();
        finish();
    }

    private void releaseCamera() {
        if (camera == null) return;
        camera.setPreviewCallback(null);
        camera.release();
        camera = null;
    }
}
