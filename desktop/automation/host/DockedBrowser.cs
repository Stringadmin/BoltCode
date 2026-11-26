using System;
using System.Collections.Generic;
using System.Drawing;
using System.Runtime.InteropServices;
using System.Threading.Tasks;
using Microsoft.Web.WebView2.Core;

namespace BoltCode.Automation
{
    internal sealed class DockedBrowser : IDisposable
    {
        [StructLayout(LayoutKind.Sequential)]
        private struct Rect { public int Left, Top, Right, Bottom; }

        [StructLayout(LayoutKind.Sequential)]
        private struct Point { public int X, Y; }

        [DllImport("user32.dll")]
        private static extern uint GetWindowThreadProcessId(IntPtr window, out int pid);

        [DllImport("user32.dll")]
        private static extern bool GetClientRect(IntPtr window, out Rect rect);

        [DllImport("user32.dll")]
        private static extern bool ClientToScreen(IntPtr window, ref Point point);

        [DllImport("user32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
        private static extern IntPtr CreateWindowEx(int exStyle, string className, string title, int style,
            int x, int y, int width, int height, IntPtr parent, IntPtr menu, IntPtr module, IntPtr parameter);

        [DllImport("user32.dll")]
        private static extern bool SetWindowPos(IntPtr window, IntPtr insertAfter, int x, int y, int width, int height, uint flags);

        [DllImport("user32.dll")]
        private static extern bool ShowWindow(IntPtr window, int command);

        [DllImport("user32.dll")]
        private static extern bool EnableWindow(IntPtr window, bool enabled);

        [DllImport("user32.dll")]
        private static extern bool DestroyWindow(IntPtr window);

        private const int ChildClipped = 0x46000000; // WS_CHILD | WS_CLIPSIBLINGS | WS_CLIPCHILDREN
        private const uint ShowWithoutActivation = 0x0050; // SWP_SHOWWINDOW | SWP_NOACTIVATE
        private const string PlacementError = "无法显示浏览器页面";

        private readonly string profile;
        private readonly int ownerPID;
        private readonly BrowserInspection inspection = new BrowserInspection();
        private CoreWebView2Controller controller;
        private IntPtr container;
        private Rectangle bounds;
        private Rectangle placedBounds;
        private Point screenOrigin;
        private ulong navigationID;
        private string error = "";
        private bool loading;
        private bool agentControl;

        public DockedBrowser(string profile, int ownerPID)
        {
            this.profile = profile;
            this.ownerPID = ownerPID;
        }

        public async Task<object> Call(string operation, Dictionary<string, string> input)
        {
            if (operation == "dock_layout")
            {
                await Layout(Host.Get(input, "target"), Host.Get(input, "value"));
                return State();
            }
            if (controller == null) throw new InvalidOperationException("请先打开浏览器面板");
            var core = controller.CoreWebView2;
            if (operation == "browser_pause" || operation == "browser_resume")
            {
                SetAgentControl(operation == "browser_resume");
                return State();
            }
            if (operation.StartsWith("browser_", StringComparison.Ordinal))
            {
                if (!agentControl) throw new InvalidOperationException("浏览器已由用户接管");
                if (operation == "browser_status") return State();
                if (operation == "browser_navigate")
                {
                    Navigate(Host.Get(input, "url"));
                    return State();
                }
                if (loading || !BrowserPage.CanBrowse(core.Source)) throw new InvalidOperationException("网页尚未打开或仍在加载");
                return await inspection.Call(core, operation, input);
            }
            if (agentControl) throw new InvalidOperationException("请先接管浏览器");
            switch (operation)
            {
                case "dock_navigate": Navigate(Host.Get(input, "url")); break;
                case "dock_back": if (core.CanGoBack) core.GoBack(); break;
                case "dock_forward": if (core.CanGoForward) core.GoForward(); break;
                case "dock_reload": if (BrowserPage.CanBrowse(core.Source)) core.Reload(); break;
                case "dock_stop":
                    core.Stop();
                    loading = false;
                    break;
                default: throw new InvalidOperationException("未知的浏览器操作");
            }
            return State();
        }

        private void Navigate(string address)
        {
            if (!BrowserPage.CanBrowse(address)) throw new InvalidOperationException("请输入 HTTP 或 HTTPS 地址");
            inspection.Invalidate();
            controller.CoreWebView2.Navigate(address);
            loading = true;
            error = "";
        }

        public async Task<object> Begin(string handle)
        {
            if (controller == null) await Initialize(OwnerWindow(handle));
            SetAgentControl(true);
            return State();
        }

        private void SetAgentControl(bool agent)
        {
            inspection.Invalidate();
            agentControl = agent;
            EnableWindow(container, !agent);
        }

        public void Hide()
        {
            bounds = Rectangle.Empty;
            if (controller != null) SetVisibility();
        }

        private object State()
        {
            var core = controller?.CoreWebView2;
            var source = core?.Source;
            return new { url = BrowserPage.CanBrowse(source) ? source : "", back = core?.CanGoBack ?? false,
                forward = core?.CanGoForward ?? false, loading, error, agentControl };
        }

        private IntPtr OwnerWindow(string handle)
        {
            if (!long.TryParse(handle, out long nativeHandle)) throw new InvalidOperationException("BoltCode 窗口不可用");
            var window = new IntPtr(nativeHandle);
            if (GetWindowThreadProcessId(window, out int pid) == 0 || pid != ownerPID)
                throw new InvalidOperationException("BoltCode 窗口不可用");
            return window;
        }

        private async Task Layout(string handle, string coordinates)
        {
            var values = coordinates.Split(',');
            if (values.Length != 4 ||
                !int.TryParse(values[0], out int x) || !int.TryParse(values[1], out int y) ||
                !int.TryParse(values[2], out int width) || !int.TryParse(values[3], out int height))
                throw new InvalidOperationException("浏览器面板位置无效");
            var window = OwnerWindow(handle);
            if (!GetClientRect(window, out Rect client))
                throw new InvalidOperationException("BoltCode 窗口不可用");
            var next = new Rectangle(x, y, Math.Max(0, width), Math.Max(0, height));
            next.Intersect(Rectangle.FromLTRB(client.Left, client.Top, client.Right, client.Bottom));
            bounds = next;
            if (bounds.Width > 0 && bounds.Height > 0 && controller == null) await Initialize(window);
            if (controller == null) return;
            var origin = new Point();
            if (ClientToScreen(window, ref origin) && (origin.X != screenOrigin.X || origin.Y != screenOrigin.Y))
            {
                screenOrigin = origin;
                controller.NotifyParentWindowPositionChanged();
            }
            SetVisibility();
        }

        private async Task Initialize(IntPtr window)
        {
            // Own the viewport HWND so its bounds and ordering can be managed
            // independently of the full-window WebView used by the app.
            container = CreateWindowEx(0, "Static", "", ChildClipped, 0, 0, 0, 0,
                window, IntPtr.Zero, IntPtr.Zero, IntPtr.Zero);
            if (container == IntPtr.Zero) throw new InvalidOperationException("无法创建浏览器显示区域");
            try
            {
                var environment = await CoreWebView2Environment.CreateAsync(null, profile);
                controller = await environment.CreateCoreWebView2ControllerAsync(container);
                controller.IsVisible = false;
                controller.AllowExternalDrop = false;
            }
            catch
            {
                Dispose();
                throw;
            }
            var core = controller.CoreWebView2;
            BrowserPage.Configure(core, () => error = "此浏览会话未开启下载");
            core.Settings.IsZoomControlEnabled = false;
            core.NavigationStarting += (sender, args) =>
            {
                if (args.Cancel) return;
                inspection.Invalidate();
                navigationID = args.NavigationId;
                loading = true;
                error = "";
            };
            core.SourceChanged += (sender, args) => { inspection.Invalidate(); SetVisibility(); };
            core.NavigationCompleted += (sender, args) =>
            {
                if (navigationID != args.NavigationId) return;
                loading = false;
                if (!args.IsSuccess && (agentControl || args.WebErrorStatus != CoreWebView2WebErrorStatus.OperationCanceled))
                    error = "网页加载失败 · " + args.WebErrorStatus;
            };
        }

        private void SetVisibility()
        {
            if (bounds.Width == 0 || bounds.Height == 0 || !BrowserPage.CanBrowse(controller.CoreWebView2.Source))
            {
                if (!placedBounds.IsEmpty)
                {
                    controller.IsVisible = false;
                    ShowWindow(container, 0); // SW_HIDE
                    placedBounds = Rectangle.Empty;
                }
                return;
            }
            if (placedBounds == bounds) return;
            if (!SetWindowPos(container, IntPtr.Zero, bounds.X, bounds.Y, bounds.Width, bounds.Height, ShowWithoutActivation))
            {
                error = PlacementError;
                return;
            }
            if (error == PlacementError) error = "";
            placedBounds = bounds;
            controller.Bounds = new Rectangle(0, 0, bounds.Width, bounds.Height);
            controller.IsVisible = true;
            controller.NotifyParentWindowPositionChanged();
        }

        public void Dispose()
        {
            controller?.Close();
            controller = null;
            if (container != IntPtr.Zero) DestroyWindow(container);
            container = IntPtr.Zero;
            placedBounds = Rectangle.Empty;
        }
    }
}
