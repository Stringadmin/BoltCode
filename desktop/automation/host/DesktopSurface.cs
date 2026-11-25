using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Linq;
using System.Runtime.InteropServices;
using System.Text;
using System.Windows.Automation;

namespace BoltCode.Automation
{
    internal sealed class DesktopSurface
    {
        private readonly int ownPID = Process.GetCurrentProcess().Id;
        private readonly int ownerPID;
        private readonly Dictionary<string, WindowEntry> windows = new Dictionary<string, WindowEntry>();
        private readonly Dictionary<string, ElementEntry> elements = new Dictionary<string, ElementEntry>();
        private string target = "", revision = "";

        public DesktopSurface(int ownerPID) { this.ownerPID = ownerPID; }

        public object Call(string op, Dictionary<string, string> input)
        {
            if (op == "desktop_windows") return ListWindows();
            string id = Host.Get(input, "target");
            if (!windows.TryGetValue(id, out WindowEntry window) || !window.StillAvailable())
                throw new InvalidOperationException("目标窗口已关闭或改变，请重新选择");
            var root = AutomationElement.FromHandle(window.Handle);
            if (op == "desktop_read") return ReadWindow(id, window, root);

            string elementID = Host.Get(input, "element");
            if (id != target || revision.Length == 0 || Host.Get(input, "revision") != revision || !elements.TryGetValue(elementID, out ElementEntry entry))
                throw new InvalidOperationException("窗口元素已改变，请重新读取");
            elements.Clear();
            revision = "";
            var element = entry.Element;
            var info = element.Current;
            if (info.IsPassword || info.IsOffscreen || !info.IsEnabled || Label(info) != entry.Label || !InsideWindow(root, element))
                throw new InvalidOperationException("窗口元素已改变，请重新读取");
            if (op == "desktop_click" && entry.Action.Contains("click") && element.TryGetCurrentPattern(InvokePattern.Pattern, out object invoker))
            {
                ((InvokePattern)invoker).Invoke();
                return new { applied = true };
            }
            if (op == "desktop_type" && entry.Action.Contains("type") && element.TryGetCurrentPattern(ValuePattern.Pattern, out object setter))
            {
                var editable = (ValuePattern)setter;
                if (!editable.Current.IsReadOnly)
                {
                    editable.SetValue(Host.Get(input, "value"));
                    return new { applied = true };
                }
            }
            throw new InvalidOperationException("该窗口控件当前不支持此操作");
        }

        private object ListWindows()
        {
            windows.Clear();
            var list = new List<object>();
            EnumWindows((hwnd, data) =>
            {
                if (list.Count >= 120) return false;
                if (!IsWindowVisible(hwnd) || hwnd == GetShellWindow() || IsIconic(hwnd)) return true;
                GetWindowThreadProcessId(hwnd, out int pid);
                if (pid == 0 || pid == ownPID || pid == ownerPID) return true;
                string title = WindowTitle(hwnd);
                if (title.Length == 0) return true;
                long created = Created(pid);
                if (created == 0) return true;
                string id = pid + ":" + hwnd.ToInt64().ToString("x") + ":" + created;
                windows[id] = new WindowEntry { Handle = hwnd, PID = pid, CreatedAt = created, Title = title };
                list.Add(new { id, title });
                return true;
            }, IntPtr.Zero);
            return list;
        }

        private object ReadWindow(string id, WindowEntry window, AutomationElement root)
        {
            target = id;
            revision = Guid.NewGuid().ToString("N");
            elements.Clear();
            var result = new List<SurfaceElement>();
            var text = new List<string>();
            var queue = new Queue<(AutomationElement Element, int Depth)>();
            queue.Enqueue((root, 0));
            var walker = TreeWalker.ControlViewWalker;
            for (int count = 0; queue.Count != 0 && count < 155 && result.Count < 50; count++)
            {
                var node = queue.Dequeue();
                var info = node.Element.Current;
                if (info.IsPassword) continue;
                if (node.Depth > 0 && !info.IsOffscreen && info.IsEnabled)
                {
                    string label = Label(info);
                    var actions = new List<string>();
                    if (node.Element.TryGetCurrentPattern(InvokePattern.Pattern, out _)) actions.Add("click");
                    if (node.Element.TryGetCurrentPattern(ValuePattern.Pattern, out object value) && !((ValuePattern)value).Current.IsReadOnly) actions.Add("type");
                    if (actions.Count > 0)
                    {
                        string elementID = "w" + (result.Count + 1);
                        string action = string.Join(" ", actions);
                        elements[elementID] = new ElementEntry { Element = node.Element, Label = label, Action = action };
                        result.Add(new SurfaceElement { id = elementID, label = label, kind = info.ControlType.ProgrammaticName, action = action });
                    }
                    else if (info.ControlType == ControlType.Text && text.Count < 20) text.Add(label);
                }
                if (node.Depth >= 10) continue;
                for (var child = walker.GetFirstChild(node.Element); child != null && queue.Count < 120; child = walker.GetNextSibling(child))
                    queue.Enqueue((child, node.Depth + 1));
            }
            return new { revision, title = window.Title, text = string.Join("\n", text.Distinct()), elements = result };
        }

        private static bool InsideWindow(AutomationElement root, AutomationElement element)
        {
            var walker = TreeWalker.ControlViewWalker;
            for (int i = 0; element != null && i < 40; i++, element = walker.GetParent(element))
                if (root.Equals(element)) return true;
            return false;
        }

        private static string Label(AutomationElement.AutomationElementInformation info)
        {
            string name = string.IsNullOrWhiteSpace(info.Name) ? info.ControlType.ProgrammaticName : info.Name;
            return name.Length > 140 ? name.Substring(0, 140) : name;
        }

        private static string WindowTitle(IntPtr hwnd)
        {
            var title = new StringBuilder(241);
            GetWindowText(hwnd, title, title.Capacity);
            return title.ToString().Trim();
        }

        private static long Created(int pid)
        {
            try { using (var process = Process.GetProcessById(pid)) return process.StartTime.ToUniversalTime().Ticks; }
            catch { return 0; }
        }

        private sealed class WindowEntry
        {
            public IntPtr Handle;
            public int PID;
            public long CreatedAt;
            public string Title;
            public bool StillAvailable()
            {
                GetWindowThreadProcessId(Handle, out int current);
                return current == PID && IsWindowVisible(Handle) && !IsIconic(Handle) && WindowTitle(Handle) == Title && Created(PID) == CreatedAt;
            }
        }

        private sealed class ElementEntry
        {
            public AutomationElement Element;
            public string Label;
            public string Action;
        }

        private delegate bool EnumWindowsCallback(IntPtr hwnd, IntPtr data);
        [DllImport("user32.dll")] private static extern bool EnumWindows(EnumWindowsCallback callback, IntPtr data);
        [DllImport("user32.dll")] private static extern bool IsWindowVisible(IntPtr hwnd);
        [DllImport("user32.dll")] private static extern bool IsIconic(IntPtr hwnd);
        [DllImport("user32.dll")] private static extern IntPtr GetShellWindow();
        [DllImport("user32.dll")] private static extern uint GetWindowThreadProcessId(IntPtr hwnd, out int processID);
        [DllImport("user32.dll", CharSet = CharSet.Unicode)] private static extern int GetWindowText(IntPtr hwnd, StringBuilder text, int max);
    }
}
