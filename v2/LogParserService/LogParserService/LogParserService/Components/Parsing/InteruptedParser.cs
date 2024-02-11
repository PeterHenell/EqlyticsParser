using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class InteruptedParser : LogParserBase
    {
        private readonly static Regex interuptedRegexp = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'actor'[a-zA-Z\s`]+?)'s (?'skill'[a-zA-Z\s\.]+?) spell (?'action'is interrupted.|fizzles!)$"
                         , RegexOptions.IgnoreCase | RegexOptions.Compiled
                         , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return interuptedRegexp.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var match = interuptedRegexp.Match(input);
            var pa = Match(match, ParseMatchTypes.InteruptedOrFizzled);
            return pa;

        }
    }
}

//Yymp the Abyssal