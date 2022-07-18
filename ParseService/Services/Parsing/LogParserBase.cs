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

        public PlayerAction TryParse(string input)
        {
            if (CanParse(input))
            {
                return Parse(input);
            }
            else 
                return null;
        }
        protected DateTime ParseDate(Match match)
        {
            DateTime parsedDate;
            if (DateTime.TryParseExact(match.Groups[1].Captures[0].Value, DateTimeParsePattern, provider,
                               DateTimeStyles.None, out parsedDate))
                return parsedDate;
            else
                throw new Exception("Could not parse " + match.Groups[1].Captures[0].Value);
        }
        protected PlayerAction Match(Match match, ParseMatchTypes parseMatchTypes)
        {
            var pa = new PlayerAction(parseMatchTypes);
            pa.EventOccuredAt = ParseDate(match);

            pa.ActingActor = GetStringFromGroup(match, "actor");
            pa.TargetActor = GetStringFromGroup(match, "target");
            pa.Action = GetStringFromGroup(match, "action");
            pa.Amount = GetIntFromGroup(match, "amount");
            pa.Skill = GetStringFromGroup(match, "skill");
            pa.Extra = GetStringFromGroup(match, "extra");
            pa.Type = GetStringFromGroup(match, "type");

            return pa;
        }
        private string GetStringFromGroup(Match match, string group)
        {
            return match.Groups[group].Success ? match.Groups[group].Captures[0].Value.Trim() : null;
        }
        private int GetIntFromGroup(Match match, string group)
        {
            return match.Groups[group].Success ? int.Parse(match.Groups[group].Captures[0].Value.Trim()) : int.MinValue;
        }
    }

    
}