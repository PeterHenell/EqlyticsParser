using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public abstract class LogParser
    {
        static string DateTimeParsePattern = "ddd MMM dd HH:mm:ss yyyy";
        static CultureInfo provider = CultureInfo.InvariantCulture;

        public abstract bool CanParse(string input);
        public abstract PlayerAction Parse(string input);
        protected static DateTime ParseDate(Match match)
        {
            DateTime parsedDate;
            if (DateTime.TryParseExact(match.Groups[1].Captures[0].Value, DateTimeParsePattern, provider,
                               DateTimeStyles.None, out parsedDate))
                return parsedDate;
            else
                throw new Exception("Could not parse " + match.Groups[1].Captures[0].Value);
        }
    }
}