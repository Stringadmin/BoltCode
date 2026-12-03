package com.stringadmin.boltcode.mobile;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.res.ColorStateList;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.text.InputFilter;
import android.view.Gravity;
import android.view.View;
import android.view.WindowInsets;
import android.widget.EditText;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import org.json.JSONArray;
import org.json.JSONObject;

import java.net.ConnectException;
import java.net.SocketTimeoutException;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

import javax.net.ssl.SSLException;

public final class MainActivity extends Activity {
    private static final int BG = 0xFF171717;
    private static final int PANEL = 0xFF232323;
    private static final int FG = 0xFFF2F2F2;
    private static final int MUTED = 0xFFB6B6B6;
    private static final int ACCENT = 0xFFDCFA87;
    private static final int LINE = 0xFF3A3A3A;

    private final Handler ui = new Handler(Looper.getMainLooper());
    private final ExecutorService reads = Executors.newSingleThreadExecutor();
    private final ExecutorService actions = Executors.newSingleThreadExecutor();
    private final Runnable pollTask = this::poll;
    private SharedPreferences preferences;
    private Connection connection;
    private String selected = "";
    private String rendered = "";
    private JSONObject state = new JSONObject();
    private boolean visible;
    private boolean online;
    private boolean busy;
    private int revision;
    private String pendingID;
    private String pendingText;
    private String pendingChat;

    private LinearLayout root;
    private LinearLayout messages;
    private LinearLayout controls;
    private ScrollView history;
    private TextView subtitle;
    private TextView chatButton;
    private TextView sendButton;
    private EditText composer;

    @Override public void onCreate(Bundle saved) {
        super.onCreate(saved);
        preferences = getSharedPreferences("boltcode_pairing", MODE_PRIVATE);
        selected = saved == null ? "" : saved.getString("selected", "");
        buildLayout();
        if (saved != null) composer.setText(saved.getString("draft", ""));
        String code = preferences.getString("code", "");
        if (!code.isEmpty()) {
            try { connection = new Connection(code); }
            catch (Exception invalid) { forget(); }
        }
        render();
    }

    @Override public void onSaveInstanceState(Bundle out) {
        out.putString("selected", selected);
        out.putString("draft", composer.getText().toString());
        super.onSaveInstanceState(out);
    }

    @Override public void onResume() {
        super.onResume();
        visible = true;
        if (connection != null) refresh();
    }

    @Override public void onPause() {
        visible = false;
        ui.removeCallbacks(pollTask);
        super.onPause();
    }

    @Override public void onDestroy() {
        ui.removeCallbacksAndMessages(null);
        reads.shutdownNow();
        actions.shutdownNow();
        super.onDestroy();
    }

    private void buildLayout() {
        root = column();
        root.setBackgroundColor(BG);
        if (Build.VERSION.SDK_INT >= 30) getWindow().setDecorFitsSystemWindows(false);
        root.setOnApplyWindowInsetsListener((view, insets) -> {
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets spacing = insets.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                root.setPadding(spacing.left, spacing.top, spacing.right, spacing.bottom);
            }
            return insets;
        });
        setContentView(root);
        LinearLayout header = row();
        header.setPadding(dp(16), dp(10), dp(12), dp(10));
        ImageView mark = new ImageView(this);
        mark.setImageResource(R.drawable.ic_boltcode);
        header.addView(mark, new LinearLayout.LayoutParams(dp(38), dp(38)));
        LinearLayout identity = column();
        identity.setPadding(dp(10), 0, dp(6), 0);
        TextView title = text("BoltCode", 19, FG);
        title.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        subtitle = text("Android", 12, MUTED);
        identity.addView(title);
        identity.addView(subtitle);
        header.addView(identity, new LinearLayout.LayoutParams(0, -2, 1));
        header.addView(button("连接", false, this::pairing));
        root.addView(header);
        divider(root);
        chatButton = button("对话", false, this::chooseChat);
        LinearLayout.LayoutParams selector = new LinearLayout.LayoutParams(-1, -2);
        selector.setMargins(dp(14), dp(10), dp(14), 0);
        root.addView(chatButton, selector);

        history = new ScrollView(this);
        history.setFillViewport(true);
        history.setClipToPadding(false);
        messages = column();
        messages.setPadding(dp(14), dp(12), dp(14), dp(12));
        history.addView(messages);
        root.addView(history, new LinearLayout.LayoutParams(-1, 0, 1));

        controls = row();
        controls.setPadding(dp(14), 0, dp(14), dp(6));
        root.addView(controls);
        LinearLayout input = row();
        input.setPadding(dp(14), dp(4), dp(14), dp(12));
        composer = new EditText(this);
        composer.setTextColor(FG);
        composer.setHintTextColor(MUTED);
        composer.setHint("给 BoltCode 发消息");
        composer.setTextSize(15);
        composer.setMinHeight(dp(48));
        composer.setMaxLines(4);
        composer.setFilters(new InputFilter[] { new InputFilter.LengthFilter(4000) });
        composer.setPadding(dp(12), dp(8), dp(12), dp(8));
        composer.setBackground(shape(PANEL, LINE, 13));
        input.addView(composer, new LinearLayout.LayoutParams(0, -2, 1));
        sendButton = button("发送", true, this::send);
        LinearLayout.LayoutParams send = new LinearLayout.LayoutParams(-2, -2);
        send.leftMargin = dp(8);
        input.addView(sendButton, send);
        root.addView(input);
    }

    private void pairing() {
        LinearLayout panel = column();
        panel.setPadding(dp(20), dp(8), dp(20), 0);
        panel.addView(text("电脑打开「设置 → 手机连接」。", 14, MUTED));
        panel.addView(button("扫码配对", true, () -> {
            if (pairDialog != null) pairDialog.dismiss();
            startActivityForResult(new Intent(this, ScanActivity.class), 21);
        }));
        EditText input = new EditText(this);
        input.setHint("从桌面复制配对码");
        input.setSingleLine(true);
        input.setSelectAllOnFocus(true);
        input.setFilters(new InputFilter[]{ new InputFilter.LengthFilter(240) });
        input.setInputType(android.text.InputType.TYPE_CLASS_TEXT | android.text.InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD);
        panel.addView(input);
        AlertDialog.Builder builder = new AlertDialog.Builder(this).setTitle("手机连接").setView(panel)
                .setPositiveButton("连接", null).setNegativeButton("取消", null);
        if (connection != null) builder.setNeutralButton("忘记连接", (dialog, which) -> forget());
        pairDialog = builder.create();
        pairDialog.show();
        pairDialog.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(v -> {
            if (pair(input.getText().toString())) pairDialog.dismiss();
        });
    }

    private AlertDialog pairDialog;

    @Override protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == 21 && result == RESULT_OK && data != null) pair(data.getStringExtra("code"));
    }

    private boolean pair(String code) {
        try {
            connection = new Connection(code == null ? "" : code);
            preferences.edit().putString("code", connection.code).apply();
            selected = "";
            state = new JSONObject();
            online = false;
            render();
            subtitle.setText("正在连接…");
            refresh();
            return true;
        } catch (Exception error) {
            toast(errorText(error));
            return false;
        }
    }

    private void forget() {
        preferences.edit().remove("code").apply();
        connection = null;
        selected = "";
        online = false;
        revision++;
        state = new JSONObject();
        ui.removeCallbacks(pollTask);
        render();
    }

    private void refresh() {
        ui.removeCallbacks(pollTask);
        ui.post(pollTask);
    }

    private boolean polling;

    private void poll() {
        if (!visible || connection == null || polling || isDestroyed()) return;
        polling = true;
        Connection paired = connection;
        int requested = revision;
        String chat = selected;
        reads.execute(() -> {
            JSONObject snapshot = null;
            String problem = "";
            try { snapshot = paired.call("state?chat=" + Connection.encode(chat), null); }
            catch (Exception error) { problem = errorText(error); }
            JSONObject result = snapshot;
            String error = problem;
            ui.post(() -> {
                polling = false;
                if (isDestroyed() || connection == null) return;
                if (connection != paired || requested != revision) {
                    if (visible) refresh();
                    return;
                }
                online = result != null;
                if (online) {
                    state = result;
                    selected = result.optString("chatId");
                }
                render();
                if (!error.isEmpty()) subtitle.setText(error);
                if (visible) ui.postDelayed(pollTask, online && !state.optString("running").isEmpty() ? 1300 : 2700);
            });
        });
    }

    private JSONArray array(JSONObject data, String field) {
        JSONArray result = data.optJSONArray(field);
        return result == null ? new JSONArray() : result;
    }

    private void chooseChat() {
        JSONArray chats = array(state, "chats");
        if (!online || chats.length() == 0) return;
        List<JSONObject> entries = new ArrayList<>();
        List<String> labels = new ArrayList<>();
        for (int i = 0; i < chats.length(); i++) {
            JSONObject item = chats.optJSONObject(i);
            if (item != null) {
                entries.add(item);
                labels.add(item.optString("title", "对话"));
            }
        }
        new AlertDialog.Builder(this).setTitle("项目对话").setItems(labels.toArray(new String[0]), (dialog, which) -> {
            selected = entries.get(which).optString("id");
            revision++;
            state = new JSONObject();
            rendered = "";
            online = false;
            render();
            refresh();
        }).show();
    }

    private JSONObject chat() {
        JSONArray chats = array(state, "chats");
        for (int i = 0; i < chats.length(); i++) {
            JSONObject item = chats.optJSONObject(i);
            if (item != null && item.optString("id").equals(selected)) return item;
        }
        return new JSONObject();
    }

    private void render() {
        JSONObject chat = chat();
        boolean currentRun = !selected.isEmpty() && selected.equals(state.optString("running"));
        subtitle.setText(online ? state.optString("project") + "  ·  已连接" : connection == null ? "未连接桌面" : "正在重连…");
        chatButton.setText(chat.optString("title", "项目对话") + "  ▾");
        chatButton.setEnabled(online && array(state, "chats").length() > 0);
        composer.setEnabled(online && !selected.isEmpty());
        sendButton.setEnabled(online && !selected.isEmpty() && !busy);
        controls.removeAllViews();
        JSONObject approval = state.optJSONObject("approval");
        if (online && approval != null) controls.addView(button("待确认", true, () -> confirm(approval)));
        if (online && currentRun) controls.addView(button("停止", false, () -> task("stop", "")));
        String runState = chat.optString("runState");
        if (online && ("failed".equals(runState) || "interrupted".equals(runState))) {
            controls.addView(button("继续任务", false, () -> task("resume", "")));
        }
        if (online && chat.optBoolean("review") && state.optString("running").isEmpty()) {
            controls.addView(button("查看改动", false, this::changes));
        }

        JSONArray transcript = array(state, "messages");
        JSONArray queued = array(state, "queued");
        String stream = state.optString("stream");
        String phase = state.optString("phase");
        String signature = selected + "|" + currentRun + "|" + phase + "|" + stream + "|" + transcript + "|" + queued + "|" + online;
        if (signature.equals(rendered)) return;
        boolean follow = rendered.isEmpty() || messages.getBottom() - history.getHeight() - history.getScrollY() < dp(64);
        int scrollY = history.getScrollY();
        rendered = signature;
        messages.removeAllViews();
        if (transcript.length() == 0 && !currentRun) {
            if (connection == null) {
                card("连接电脑上的 BoltCode", "查看对话、跟进任务、确认命令。", false);
                messages.addView(button("配对桌面", true, this::pairing));
            } else if (online && selected.isEmpty()) {
                card("这里还没有对话", "先在桌面端新建一条对话。", false);
            } else {
                card("等待桌面连接", "请保持电脑上的 BoltCode 运行。", false);
            }
        }
        for (int i = 0; i < transcript.length(); i++) {
            JSONObject item = transcript.optJSONObject(i);
            if (item == null) continue;
            String role = item.optString("role");
            if ("tool".equals(role)) {
                String mark = item.optBoolean("failed") ? "×  " : "✓  ";
                TextView line = text(mark + item.optString("text") + "   " + item.optString("detail"), 12, MUTED);
                line.setPadding(dp(8), dp(5), dp(8), dp(5));
                messages.addView(line);
            } else {
                card("user".equals(role) ? "你" : "error".equals(role) ? "执行失败" : "BoltCode", item.optString("text"), "user".equals(role));
            }
        }
        if (currentRun) card("执行中", stream.isEmpty() ? phase.isEmpty() ? "Agent 正在思考" : phase : stream, false);
        if (queued.length() > 0) {
            StringBuilder pending = new StringBuilder();
            for (int i = 0; i < queued.length(); i++) {
                if (i > 0) pending.append('\n');
                pending.append(queued.optString(i));
            }
            card("待发送 · " + queued.length(), pending.toString(), false);
        }
        history.post(() -> {
            if (follow) history.fullScroll(View.FOCUS_DOWN);
            else history.scrollTo(0, scrollY);
        });
    }

    private void send() {
        String text = composer.getText().toString().trim();
        if (!text.isEmpty()) task("send", text);
    }

    private void task(String op, String text) {
        if (busy || !online || selected.isEmpty()) return;
        String chatID = selected;
        try {
            if (!chatID.equals(pendingChat) || !text.equals(pendingText) || pendingID == null || !op.equals("send")) {
                pendingID = Connection.id();
                pendingChat = chatID;
                pendingText = text;
            }
            JSONObject request = new JSONObject().put("id", pendingID).put("chatId", chatID).put("op", op).put("text", text);
            busy = true;
            render();
            call("task", request, data -> {
                busy = false;
                pendingID = null;
                if (op.equals("send")) {
                    if (selected.equals(chatID) && composer.getText().toString().trim().equals(text)) composer.setText("");
                    toast("已交给桌面队列");
                }
                refresh();
                render();
            }, () -> { busy = false; render(); });
        } catch (Exception error) {
            busy = false;
            toast(errorText(error));
        }
    }

    private void confirm(JSONObject approval) {
        TextView command = text(state.optString("project") + "\n" + state.optString("approvalWorkdir") + "\n\n" + approval.optString("command"), 14, FG);
        command.setPadding(dp(20), dp(8), dp(20), dp(4));
        command.setTypeface(Typeface.MONOSPACE);
        command.setTextIsSelectable(true);
        ScrollView scroll = new ScrollView(this);
        scroll.addView(command);
        new AlertDialog.Builder(this).setTitle("允许运行此命令？").setView(scroll)
                .setPositiveButton("允许本次", (dialog, which) -> answer(approval, true))
                .setNeutralButton("拒绝", (dialog, which) -> answer(approval, false))
                .setNegativeButton("稍后", null).show();
    }

    private void answer(JSONObject approval, boolean allowed) {
        try {
            call("approval", new JSONObject().put("id", approval.optString("id")).put("allowed", allowed), data -> refresh(), () -> {});
        } catch (Exception error) { toast(errorText(error)); }
    }

    private void changes() {
        String chatID = selected;
        String path = "changes?chat=" + Connection.encode(chatID);
        call(path, null, data -> {
            JSONArray files = array(data, "files");
            List<JSONObject> entries = new ArrayList<>();
            List<String> names = new ArrayList<>();
            for (int i = 0; i < files.length(); i++) {
                JSONObject file = files.optJSONObject(i);
                if (file != null) {
                    entries.add(file);
                    names.add(file.optString("path") + "   +" + file.optInt("added") + "  −" + file.optInt("deleted"));
                }
            }
            if (names.isEmpty()) {
                toast("没有文件改动");
                return;
            }
            new AlertDialog.Builder(this).setTitle("改动文件").setItems(names.toArray(new String[0]), (dialog, which) -> {
                String file = entries.get(which).optString("path");
                call(path + "&token=" + Connection.encode(data.optString("token")) + "&file=" + Connection.encode(file),
                        null, patch -> showDiff(file, patch.optString("diff")), () -> {});
            }).setNegativeButton("关闭", null).show();
        }, () -> {});
    }

    private void showDiff(String file, String diff) {
        android.text.SpannableString colored = new android.text.SpannableString(diff);
        int offset = 0;
        for (String line : diff.split("\n", -1)) {
            if (line.startsWith("+") || line.startsWith("-")) {
                int color = line.startsWith("+") ? 0xFFA6E3A1 : 0xFFF3A3A3;
                colored.setSpan(new android.text.style.ForegroundColorSpan(color), offset, offset + line.length(), 0);
            }
            offset += line.length() + 1;
        }
        TextView text = text("", 12, FG);
        text.setPadding(dp(16), dp(8), dp(16), dp(12));
        text.setTypeface(Typeface.MONOSPACE);
        text.setText(colored);
        text.setTextIsSelectable(true);
        ScrollView patch = new ScrollView(this);
        patch.addView(text);
        new AlertDialog.Builder(this).setTitle(file).setView(patch).setPositiveButton("关闭", null).show();
    }

    private interface Result { void received(JSONObject data); }

    private void call(String path, JSONObject request, Result callback, Runnable failed) {
        Connection paired = connection;
        if (paired == null) return;
        actions.execute(() -> {
            try {
                JSONObject data = paired.call(path, request);
                ui.post(() -> {
                    if (!isDestroyed() && connection == paired) callback.received(data);
                    else if (!isDestroyed()) failed.run();
                });
            } catch (Exception error) {
                ui.post(() -> {
                    if (!isDestroyed()) {
                        toast(errorText(error));
                        failed.run();
                    }
                });
            }
        });
    }

    private String errorText(Exception error) {
        if (error instanceof SSLException) return "桌面连接已变更，请重新配对";
        if (error instanceof SocketTimeoutException || error instanceof ConnectException) return "无法连接电脑，请检查局域网";
        String message = error.getMessage();
        return message == null || message.isEmpty() ? "连接失败" : message;
    }

    private void card(String heading, String body, boolean mine) {
        LinearLayout card = column();
        card.setPadding(dp(13), dp(10), dp(13), dp(11));
        card.setBackground(shape(mine ? 0xFF2B3045 : PANEL, LINE, 12));
        TextView title = text(heading, 12, mine ? MUTED : ACCENT);
        title.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        card.addView(title);
        TextView content = text(body, 15, FG);
        content.setPadding(0, dp(4), 0, 0);
        content.setTextIsSelectable(true);
        card.addView(content);
        LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(-1, -2);
        params.bottomMargin = dp(8);
        if (mine) params.leftMargin = dp(30);
        messages.addView(card, params);
    }

    private TextView button(String label, boolean accent, Runnable click) {
        TextView view = text(label, 14, accent ? 0xFF222816 : FG);
        view.setGravity(Gravity.CENTER);
        view.setPadding(dp(12), dp(8), dp(12), dp(8));
        view.setMinHeight(dp(44));
        view.setTypeface(Typeface.DEFAULT, Typeface.BOLD);
        view.setBackground(new RippleDrawable(ColorStateList.valueOf(0x33444444),
                shape(accent ? ACCENT : PANEL, accent ? ACCENT : LINE, 10), null));
        view.setFocusable(true);
        view.setOnClickListener(v -> click.run());
        view.setAccessibilityDelegate(new View.AccessibilityDelegate() {
            @Override public void onInitializeAccessibilityNodeInfo(View host, android.view.accessibility.AccessibilityNodeInfo info) {
                super.onInitializeAccessibilityNodeInfo(host, info);
                info.setClassName("android.widget.Button");
            }
        });
        return view;
    }

    private TextView text(String label, int size, int color) {
        TextView view = new TextView(this);
        view.setText(label);
        view.setTextSize(size);
        view.setTextColor(color);
        return view;
    }

    private LinearLayout column() {
        LinearLayout layout = new LinearLayout(this);
        layout.setOrientation(LinearLayout.VERTICAL);
        return layout;
    }

    private LinearLayout row() {
        LinearLayout layout = new LinearLayout(this);
        layout.setGravity(Gravity.CENTER_VERTICAL);
        return layout;
    }

    private void divider(LinearLayout layout) {
        View line = new View(this);
        line.setBackgroundColor(LINE);
        layout.addView(line, new LinearLayout.LayoutParams(-1, dp(1)));
    }

    private GradientDrawable shape(int color, int border, int radius) {
        GradientDrawable shape = new GradientDrawable();
        shape.setColor(color);
        shape.setStroke(dp(1), border);
        shape.setCornerRadius(dp(radius));
        return shape;
    }

    private int dp(int value) {
        return Math.round(getResources().getDisplayMetrics().density * value);
    }

    private void toast(String message) {
        Toast.makeText(this, message, Toast.LENGTH_SHORT).show();
    }
}
