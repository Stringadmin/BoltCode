using System;
using System.Collections.Generic;
using System.Drawing;
using System.IO;
using System.Reflection;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

namespace BoltCode.Automation
{
    internal sealed class BrowserForm : Form
    {
        private readonly WebView2 view = new WebView2 { Dock = DockStyle.Fill, AllowExternalDrop = false };
        private readonly TextBox address = new TextBox { Dock = DockStyle.Fill, AccessibleName = "地址" };
        private readonly Label status = new Label { Dock = DockStyle.Bottom, Height = 25, Padding = new Padding(10, 4, 0, 0), Text = "独立浏览会话" };
        private readonly JavaScriptSerializer json = new JavaScriptSerializer { MaxJsonLength = 256 * 1024 };
        private readonly string profile;
        private readonly string script;
        private Task initialization;
        private TaskCompletionSource<bool> navigation;
        private string revision = "", source = "";
        private bool loading;
        private ulong navigationID;
        private readonly Dictionary<string, string> signatures = new Dictionary<string, string>();

        public BrowserForm(string profile)
        {
            this.profile = profile;
            using (var reader = new StreamReader(Assembly.GetExecutingAssembly().GetManifestResourceStream("BrowserActions.js"))) script = reader.ReadToEnd();
            Text = "BoltCode 浏览器";
            Width = 1080;
            Height = 750;
            MinimumSize = new Size(480, 320);
            StartPosition = FormStartPosition.CenterScreen;
            Font = new Font("Segoe UI", 10);
            AutoScaleMode = AutoScaleMode.Dpi;
            var bar = new TableLayoutPanel { Dock = DockStyle.Top, Height = 38, Padding = new Padding(5, 4, 5, 0), ColumnCount = 5, RowCount = 1 };
            foreach (var width in new[] { 36, 36, 36 }) bar.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, width));
            bar.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            bar.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 56));
            bar.Controls.Add(Button("←", "后退", async () => { await Ready(); if (view.CoreWebView2.CanGoBack) view.CoreWebView2.GoBack(); }), 0, 0);
            bar.Controls.Add(Button("→", "前进", async () => { await Ready(); if (view.CoreWebView2.CanGoForward) view.CoreWebView2.GoForward(); }), 1, 0);
            bar.Controls.Add(Button("↻", "刷新", async () => { await Ready(); view.CoreWebView2.Reload(); }), 2, 0);
            bar.Controls.Add(address, 3, 0);
            bar.Controls.Add(Button("打开", "打开网页", OpenAddress), 4, 0);
            address.KeyDown += async (sender, e) => { if (e.KeyCode == Keys.Enter) { e.SuppressKeyPress = true; await OpenAddress(); } };
            Controls.Add(view);
            Controls.Add(status);
            Controls.Add(bar);
        }

        private Button Button(string label, string name, Func<Task> action)
        {
            var button = new Button { Text = label, AccessibleName = name, Dock = DockStyle.Fill, FlatStyle = FlatStyle.Flat, Margin = new Padding(2, 0, 2, 4) };
            button.FlatAppearance.BorderColor = Color.FromArgb(212, 216, 223);
            button.Click += async (sender, args) => { try { await action(); } catch (Exception error) { status.Text = error.Message; } };
            return button;
        }

        private async Task OpenAddress()
        {
            string url = address.Text.Trim();
            if (!url.Contains("://")) url = "https://" + url;
            try { await Navigate(url); }
            catch (Exception error) { status.Text = error.Message; }
        }

        private static bool CanBrowse(string address, bool blank = false)
        {
            if (blank && address == "about:blank") return true;
            return Uri.TryCreate(address, UriKind.Absolute, out Uri uri) && uri.Host.Length > 0 && uri.UserInfo.Length == 0 &&
                (uri.Scheme == Uri.UriSchemeHttp || uri.Scheme == Uri.UriSchemeHttps);
        }

        public Task Ready() => initialization ?? (initialization = Initialize());

        private async Task Initialize()
        {
            var environment = await CoreWebView2Environment.CreateAsync(null, profile);
            await view.EnsureCoreWebView2Async(environment);
            var core = view.CoreWebView2;
            core.Settings.AreHostObjectsAllowed = false;
            core.Settings.IsWebMessageEnabled = false;
            core.Settings.AreDefaultScriptDialogsEnabled = false;
            core.Settings.IsPasswordAutosaveEnabled = false;
            core.Settings.IsGeneralAutofillEnabled = false;
            core.Settings.AreDevToolsEnabled = false;
            core.NavigationStarting += (sender, args) =>
            {
                if (!CanBrowse(args.Uri, true)) { args.Cancel = true; return; }
                loading = true;
                navigationID = args.NavigationId;
                InvalidateSnapshot();
                status.Text = "正在加载网页…";
            };
            core.FrameNavigationStarting += (sender, args) => { if (!CanBrowse(args.Uri, true)) args.Cancel = true; };
            core.SourceChanged += (sender, args) => { InvalidateSnapshot(); address.Text = core.Source; };
            core.NavigationCompleted += (sender, args) =>
            {
                if (args.NavigationId != navigationID) return;
                loading = false;
                status.Text = args.IsSuccess ? "独立浏览会话" : "网页加载失败 · " + args.WebErrorStatus;
                navigation?.TrySetResult(args.IsSuccess);
            };
            core.NewWindowRequested += (sender, args) =>
            {
                args.Handled = true;
                if (args.IsUserInitiated && CanBrowse(args.Uri)) core.Navigate(args.Uri);
            };
            core.PermissionRequested += (sender, args) => args.State = CoreWebView2PermissionState.Deny;
            core.LaunchingExternalUriScheme += (sender, args) => args.Cancel = true;
            core.DownloadStarting += (sender, args) => { args.Handled = true; args.Cancel = true; status.Text = "此浏览会话未开启下载"; };
        }

        public async Task<object> Navigate(string url)
        {
            if (!CanBrowse(url)) throw new InvalidOperationException("请输入 HTTP 或 HTTPS 地址");
            await Ready();
            var completion = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
            navigation?.TrySetCanceled();
            navigation = completion;
            try
            {
                InvalidateSnapshot();
                view.CoreWebView2.Navigate(url);
                if (await Task.WhenAny(completion.Task, Task.Delay(14000)) != completion.Task)
                    throw new InvalidOperationException("网页加载超时，请稍后读取页面");
                if (!await completion.Task) throw new InvalidOperationException(status.Text);
                return new { opened = true, url = DisplayURL(view.CoreWebView2.Source) };
            }
            finally { if (ReferenceEquals(navigation, completion)) navigation = null; }
        }

        public async Task<object> Call(string op, Dictionary<string, string> input)
        {
            await Ready();
            string current = view.CoreWebView2.Source;
            if (!CanBrowse(current) || loading || navigation != null) throw new InvalidOperationException("网页尚未加载完成");
            if (op == "browser_read")
            {
                var result = await Evaluate("read", new { });
                if (current != view.CoreWebView2.Source) throw new InvalidOperationException("页面已改变，请重新读取");
                InvalidateSnapshot();
                revision = Guid.NewGuid().ToString("N");
                source = current;
                var elements = new List<object>();
                foreach (var item in (object[])result["items"])
                {
                    var itemData = (Dictionary<string, object>)item;
                    var element = (Dictionary<string, object>)itemData["element"];
                    signatures[(string)element["id"]] = (string)itemData["signature"];
                    elements.Add(element);
                }
                return new { revision, title = result["title"], url = DisplayURL(source), text = result["text"], elements };
            }
            string id = Host.Get(input, "element");
            if (revision.Length == 0 || Host.Get(input, "revision") != revision || current != source || !signatures.TryGetValue(id, out string signature))
                throw new InvalidOperationException("页面或元素已改变，请重新读取页面");
            var resultAction = await Evaluate(op == "browser_click" ? "click" : "type", new { element = id, signature, url = source, value = Host.Get(input, "value") });
            InvalidateSnapshot();
            if (resultAction.TryGetValue("error", out object error)) throw new InvalidOperationException(error.ToString());
            return new { applied = true };
        }

        private async Task<Dictionary<string, object>> Evaluate(string mode, object args)
        {
            string values = json.Serialize(args).Replace("\u2028", "\\u2028").Replace("\u2029", "\\u2029");
            string result = await view.CoreWebView2.ExecuteScriptAsync("(" + script + ")('" + mode + "'," + values + ")");
            return json.DeserializeObject(result) as Dictionary<string, object> ?? throw new InvalidOperationException("无法读取当前页面");
        }

        private void InvalidateSnapshot() { revision = ""; source = ""; signatures.Clear(); }
        private static string DisplayURL(string url) => new Uri(url).GetLeftPart(UriPartial.Path);
    }
}
