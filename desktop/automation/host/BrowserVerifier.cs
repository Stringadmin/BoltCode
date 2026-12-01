using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.Drawing.Imaging;
using System.IO;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using Microsoft.Web.WebView2.Core;

namespace BoltCode.Automation
{
    internal sealed class BrowserVerifier
    {
        private static readonly string StepsScript = ReadScript();
        private readonly string profile;
        private readonly JavaScriptSerializer json = new JavaScriptSerializer { MaxJsonLength = 256 * 1024 };
        private CoreWebView2Environment environment;

        public BrowserVerifier(string profile) { this.profile = profile; }

        public async Task<object> Run(string address, string steps)
        {
            if (!BrowserPage.CanBrowse(address) || !Uri.TryCreate(address, UriKind.Absolute, out Uri origin) || !origin.IsLoopback)
                throw new InvalidOperationException("验收必须使用本机开发地址");
            var recipe = json.Deserialize<Dictionary<string, string>[]>(steps);
            var logs = new List<Log>();
            var runtime = Stopwatch.StartNew();
            CoreWebView2Controller controller = null;
            try
            {
                if (environment == null) environment = await CoreWebView2Environment.CreateAsync(null, profile);
                var options = environment.CreateCoreWebView2ControllerOptions();
                options.ProfileName = "Verification";
                options.IsInPrivateModeEnabled = true;
                // HWND_MESSAGE creates a controller with no visible window.
                controller = await environment.CreateCoreWebView2ControllerAsync(new IntPtr(-3), options);
                controller.Bounds = new System.Drawing.Rectangle(0, 0, 1024, 768);
                var core = controller.CoreWebView2;
                string blocked = "";
                BrowserPage.Configure(core, () => blocked = "网页验收已拦截下载", openUserPopups: false);
                core.NewWindowRequested += (sender, args) => blocked = "网页验收需要在当前页面操作";
                core.NavigationStarting += (sender, args) =>
                {
                    if (SameOrigin(args.Uri, origin)) return;
                    args.Cancel = true;
                    blocked = "页面尝试跳出已批准的本机站点";
                };
                core.FrameNavigationStarting += (sender, args) =>
                {
                    if (args.Uri != "about:blank" && !SameOrigin(args.Uri, origin)) args.Cancel = true;
                };
                core.AddWebResourceRequestedFilter("*", CoreWebView2WebResourceContext.All, CoreWebView2WebResourceRequestSourceKinds.All);
                core.WebResourceRequested += (sender, args) =>
                {
                    string url = args.Request.Uri;
                    if (SameOrigin(url, origin) || url.StartsWith("data:", StringComparison.OrdinalIgnoreCase)) return;
                    args.Response = environment.CreateWebResourceResponse(null, 403, "Forbidden", "");
                };

                logs.Add(await Navigate(core, () => core.Navigate(address), () => blocked));
                if (logs[0].status != "passed") return new { status = "error", steps = logs };
                foreach (var step in recipe)
                {
                    if (runtime.ElapsedMilliseconds > 15000)
                    {
                        logs.Add(new Log("error", "验收超时"));
                        break;
                    }
                    if (blocked.Length != 0 || !SameOrigin(core.Source, origin))
                    {
                        logs.Add(new Log("error", blocked.Length != 0 ? blocked : "网页已离开验收站点"));
                        break;
                    }
                    var result = Host.Get(step, "action") == "reload"
                        ? await Navigate(core, core.Reload, () => blocked)
                        : await Execute(core, step, () => blocked);
                    logs.Add(result);
                    if (result.status != "passed") break;
                }
                string screenshot = null, captureError = null;
                if (blocked.Length == 0 && SameOrigin(core.Source, origin))
                {
                    try { screenshot = await Capture(core); }
                    catch (Exception) { captureError = "页面截图未能保存"; }
                }
                return new { status = logs[logs.Count - 1].status, steps = logs, screenshot, captureError };
            }
            catch (Exception error)
            {
                return new { status = "error", steps = logs, error = error.Message };
            }
            finally { controller?.Close(); }
        }

        private static bool SameOrigin(string address, Uri origin) =>
            Uri.TryCreate(address, UriKind.Absolute, out Uri value) && value.UserInfo.Length == 0 &&
            value.Scheme == origin.Scheme && value.Port == origin.Port && String.Equals(value.Host, origin.Host, StringComparison.OrdinalIgnoreCase);

        private static async Task<string> Capture(CoreWebView2 core)
        {
            const int limit = 128 * 1024;
            using (var stream = new MemoryStream())
            {
                await core.CapturePreviewAsync(CoreWebView2CapturePreviewImageFormat.Jpeg, stream);
                if (stream.Length > 0 && stream.Length <= limit) return Convert.ToBase64String(stream.ToArray());
                stream.Position = 0;
                using (var source = Image.FromStream(stream))
                using (var scaled = new Bitmap(source, new Size(640, 480)))
                using (var compact = new MemoryStream())
                {
                    scaled.Save(compact, ImageFormat.Jpeg);
                    if (compact.Length > limit) throw new IOException();
                    return Convert.ToBase64String(compact.ToArray());
                }
            }
        }

        private static async Task<Log> Navigate(CoreWebView2 core, Action action, Func<string> blocked)
        {
            var completed = new TaskCompletionSource<Log>();
            EventHandler<CoreWebView2NavigationCompletedEventArgs> handler = (sender, args) =>
            {
                completed.TrySetResult(args.IsSuccess && args.HttpStatusCode < 400
                    ? new Log("passed", "页面已加载")
                    : new Log("error", args.HttpStatusCode >= 400 ? "页面返回 HTTP " + args.HttpStatusCode : "页面加载失败 · " + args.WebErrorStatus));
            };
            core.NavigationCompleted += handler;
            try
            {
                action();
                var result = await Task.WhenAny(completed.Task, Task.Delay(4000)) == completed.Task
                    ? await completed.Task : new Log("error", "页面加载超时");
                return blocked().Length == 0 ? result : new Log("error", blocked());
            }
            finally { core.NavigationCompleted -= handler; }
        }

        private async Task<Log> Execute(CoreWebView2 core, Dictionary<string, string> step, Func<string> blocked)
        {
            string argument = json.Serialize(step).Replace("\u2028", "\\u2028").Replace("\u2029", "\\u2029");
            var timer = Stopwatch.StartNew();
            Log result = null;
            do
            {
                if (blocked().Length != 0) return new Log("error", blocked());
                string raw = await core.ExecuteScriptAsync("(" + StepsScript + ")(" + argument + ")");
                result = json.Deserialize<Log>(raw);
                if (result != null && result.status != "retry" && result.status != "failed") return result;
                await Task.Delay(90);
            } while (timer.ElapsedMilliseconds < 2000);
            if (result == null) return new Log("error", "网页执行环境未准备好");
            return result.status == "retry" ? new Log("error", result.detail) : result;
        }

        private static string ReadScript()
        {
            using (var reader = new StreamReader(typeof(BrowserVerifier).Assembly.GetManifestResourceStream("BrowserCheckSteps.js")))
                return reader.ReadToEnd();
        }

        public sealed class Log
        {
            public string status { get; set; }
            public string detail { get; set; }
            public Log() { }
            public Log(string status, string detail) { this.status = status; this.detail = detail; }
        }
    }
}
