using System;
using System.Collections.Generic;
using System.IO;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using Microsoft.Web.WebView2.Core;

namespace BoltCode.Automation
{
    internal sealed class BrowserInspection
    {
        private static readonly string Script = ReadScript();
        private readonly JavaScriptSerializer json = new JavaScriptSerializer { MaxJsonLength = 256 * 1024 };
        private readonly Dictionary<string, string> signatures = new Dictionary<string, string>();
        private string revision = "", source = "";

        public async Task<object> Call(CoreWebView2 core, string operation, Dictionary<string, string> input)
        {
            var current = core.Source;
            if (operation == "browser_read")
            {
                var result = await Evaluate(core, "read", new { });
                if (current != core.Source) throw new InvalidOperationException("页面已改变，请重新读取");
                Invalidate();
                revision = Guid.NewGuid().ToString("N");
                source = current;
                var elements = new List<object>();
                foreach (var item in (object[])result["items"])
                {
                    var data = (Dictionary<string, object>)item;
                    var element = (Dictionary<string, object>)data["element"];
                    signatures[(string)element["id"]] = (string)data["signature"];
                    elements.Add(element);
                }
                return new { revision, title = result["title"], url = new Uri(source).GetLeftPart(UriPartial.Path), text = result["text"], elements };
            }
            string id = Host.Get(input, "element");
            if (revision.Length == 0 || Host.Get(input, "revision") != revision || current != source || !signatures.TryGetValue(id, out string signature))
                throw new InvalidOperationException("页面或元素已改变，请重新读取页面");
            var args = new { element = id, signature, url = source, value = Host.Get(input, "value") };
            Invalidate();
            var action = await Evaluate(core, operation == "browser_click" ? "click" : "type", args);
            if (action.TryGetValue("error", out object error)) throw new InvalidOperationException(error.ToString());
            return new { applied = true };
        }

        public void Invalidate() { revision = ""; source = ""; signatures.Clear(); }

        private async Task<Dictionary<string, object>> Evaluate(CoreWebView2 core, string mode, object args)
        {
            string values = json.Serialize(args).Replace("\u2028", "\\u2028").Replace("\u2029", "\\u2029");
            string result = await core.ExecuteScriptAsync("(" + Script + ")('" + mode + "'," + values + ")");
            return json.DeserializeObject(result) as Dictionary<string, object> ?? throw new InvalidOperationException("无法读取当前页面");
        }

        private static string ReadScript()
        {
            using (var reader = new StreamReader(typeof(BrowserInspection).Assembly.GetManifestResourceStream("BrowserActions.js")))
                return reader.ReadToEnd();
        }
    }
}
