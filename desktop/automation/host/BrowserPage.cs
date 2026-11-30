using System;
using Microsoft.Web.WebView2.Core;

namespace BoltCode.Automation
{
    internal static class BrowserPage
    {
        public static bool CanBrowse(string address, bool blank = false)
        {
            if (blank && address == "about:blank") return true;
            return Uri.TryCreate(address, UriKind.Absolute, out Uri uri) && uri.Host.Length > 0 && uri.UserInfo.Length == 0 &&
                (uri.Scheme == Uri.UriSchemeHttp || uri.Scheme == Uri.UriSchemeHttps);
        }

        public static void Configure(CoreWebView2 core, Action downloadBlocked, bool openUserPopups = true)
        {
            core.Settings.AreHostObjectsAllowed = false;
            core.Settings.IsWebMessageEnabled = false;
            core.Settings.AreDefaultScriptDialogsEnabled = false;
            core.Settings.IsPasswordAutosaveEnabled = false;
            core.Settings.IsGeneralAutofillEnabled = false;
            core.Settings.AreDevToolsEnabled = false;
            core.NavigationStarting += (sender, args) => { if (!CanBrowse(args.Uri, true)) args.Cancel = true; };
            core.FrameNavigationStarting += (sender, args) => { if (!CanBrowse(args.Uri, true)) args.Cancel = true; };
            core.NewWindowRequested += (sender, args) =>
            {
                args.Handled = true;
                if (openUserPopups && args.IsUserInitiated && CanBrowse(args.Uri)) core.Navigate(args.Uri);
            };
            core.PermissionRequested += (sender, args) => args.State = CoreWebView2PermissionState.Deny;
            core.LaunchingExternalUriScheme += (sender, args) => args.Cancel = true;
            core.DownloadStarting += (sender, args) => { args.Handled = true; args.Cancel = true; downloadBlocked(); };
        }
    }
}
