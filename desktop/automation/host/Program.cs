using System;
using System.Collections.Generic;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;

namespace BoltCode.Automation
{
    internal static class Program
    {
        [DllImport("user32.dll")]
        private static extern bool SetProcessDpiAwarenessContext(IntPtr context);

        [STAThread]
        public static void Main(string[] args)
        {
            if (args.Length != 2 || !int.TryParse(args[1], out int ownerPID)) return;
            try { SetProcessDpiAwarenessContext(new IntPtr(-4)); } catch (EntryPointNotFoundException) { }
            Application.EnableVisualStyles();
            Application.SetCompatibleTextRenderingDefault(false);
            using (var context = new ApplicationContext())
            using (var dispatch = new Control())
            {
                _ = dispatch.Handle;
                var host = new Host(args[0], ownerPID);
                Task.Run(async () =>
                {
                    var json = new JavaScriptSerializer { MaxJsonLength = 256 * 1024, RecursionLimit = 32 };
                    using (var input = new StreamReader(Console.OpenStandardInput(), new UTF8Encoding(false)))
                    using (var output = new StreamWriter(Console.OpenStandardOutput(), new UTF8Encoding(false)) { AutoFlush = true })
                    {
                        try
                        {
                            string line;
                            while ((line = await input.ReadLineAsync().ConfigureAwait(false)) != null)
                            {
                                try
                                {
                                    var request = json.Deserialize<Dictionary<string, string>>(line);
                                    var completion = new TaskCompletionSource<object>(TaskCreationOptions.RunContinuationsAsynchronously);
                                    dispatch.BeginInvoke(new Action(async () =>
                                    {
                                        try { completion.TrySetResult(await host.Call(request)); }
                                        catch (Exception error) { completion.TrySetException(error); }
                                    }));
                                    var value = await completion.Task.ConfigureAwait(false);
                                    await output.WriteLineAsync(json.Serialize(new { value })).ConfigureAwait(false);
                                }
                                catch (Exception error)
                                {
                                    await output.WriteLineAsync(json.Serialize(new { error = error.Message })).ConfigureAwait(false);
                                }
                            }
                        }
                        catch (IOException) { }
                        finally
                        {
                            if (!dispatch.IsDisposed) dispatch.BeginInvoke(new Action(context.ExitThread));
                        }
                    }
                });
                Application.Run(context);
                host.Close();
            }
        }
    }

    internal sealed class Host
    {
        private readonly string profile;
        private readonly DesktopSurface desktop;
        private readonly DockedBrowser dock;
        private BrowserForm browser;

        public Host(string profile, int ownerPID)
        {
            this.profile = profile;
            desktop = new DesktopSurface(ownerPID);
            dock = new DockedBrowser(profile, ownerPID);
        }

        public static string Get(Dictionary<string, string> input, string key) => input.TryGetValue(key, out string value) ? value ?? "" : "";

        public async Task<object> Call(Dictionary<string, string> input)
        {
            string op = Get(input, "op");
            if (op.StartsWith("dock_", StringComparison.Ordinal)) return await dock.Call(op, input);
            switch (op)
            {
                case "desktop_windows":
                case "desktop_read":
                case "desktop_click":
                case "desktop_type":
                    return await Task.Run(() => desktop.Call(op, input));
                case "browser_show":
                case "browser_navigate":
                    if (browser == null || browser.IsDisposed) browser = new BrowserForm(profile);
                    browser.Show();
                    browser.Activate();
                    await browser.Ready();
                    if (op == "browser_show") return new { opened = true };
                    return await browser.Navigate(Get(input, "url"));
                case "browser_read":
                case "browser_click":
                case "browser_type":
                    if (browser == null || browser.IsDisposed) throw new InvalidOperationException("请先打开 BoltCode 浏览器");
                    return await browser.Call(op, input);
                default:
                    throw new InvalidOperationException("未知的桌面操作");
            }
        }

        public void Close()
        {
            dock.Dispose();
            if (browser != null && !browser.IsDisposed) browser.Dispose();
        }
    }

    internal sealed class SurfaceElement
    {
        public string id { get; set; }
        public string label { get; set; }
        public string kind { get; set; }
        public string action { get; set; }
    }
}
