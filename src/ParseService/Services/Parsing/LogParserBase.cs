using ParseService.Model;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public abstract class LogParserBase
    {
        static string DateTimeParsePattern = "ddd MMM dd HH:mm:ss yyyy";
        static CultureInfo provider = CultureInfo.InvariantCulture;

        public abstract bool CanParse(string input);
        public abstract PlayerAction Parse(string input);

        protected DateTime ParseDate(Match match)
        {
            DateTime parsedDate;
            if (DateTime.TryParseExact(match.Groups["occuredAt"].Captures[0].Value,
                DateTimeParsePattern, provider,
                DateTimeStyles.None, out parsedDate))
            {
                // storing data in UTC
                //var dateTimeUnspec = DateTime.SpecifyKind(parsedDate, DateTimeKind.Unspecified);
                //var utcDateTime = TimeZoneInfo.ConvertTimeToUtc(dateTimeUnspec, TimeZoneInfo.Local);
                //return utcDateTime;
                
                return parsedDate;
            }
            else
                throw new Exception("Could not parse " + match.Groups[1].Captures[0].Value);
        }
        protected PlayerAction Match(Match match, ParseMatchTypes parseMatchTypes)
        {
            var pa = new PlayerAction(parseMatchTypes)
            {
                EventOccuredAt = ParseDate(match),
                ActingActor = GetStringFromGroup(match, "actor"),
                TargetActor = GetStringFromGroup(match, "target"),
                Action = GetStringFromGroup(match, "action"),
                Amount = GetIntFromGroup(match, "amount"),
                UnrealizedAmount = GetIntFromGroup(match, "unrealizedAmount"),
                Skill = GetStringFromGroup(match, "skill"),
                Extra = GetStringFromGroup(match, "extra"),
                Type = GetStringFromGroup(match, "type"),
                What = GetStringFromGroup(match, "what")
            };

            if (pa.TargetActor is not null)
            {
                if (pa.TargetActor.Equals("himself", StringComparison.CurrentCultureIgnoreCase)
                    || pa.TargetActor.Equals("herself", StringComparison.CurrentCultureIgnoreCase)
                    || pa.TargetActor.Equals("itself", StringComparison.CurrentCultureIgnoreCase))
                    pa.TargetActor = pa.ActingActor;
            }

            return pa;
        }
        private static string GetStringFromGroup(Match match, string group)
        {
            return match.Groups[group].Success ? match.Groups[group].Captures[0].Value.Trim() : null;
        }
        private static int? GetIntFromGroup(Match match, string group)
        {
            if (match.Groups[group].Success)
            {
                if (int.TryParse(match.Groups[group].Captures[0].Value.Trim(), out int i))
                    return i;

            }
            return null;
        }
    }
}