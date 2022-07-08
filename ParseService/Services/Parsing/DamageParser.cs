using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class DamageParser : LogParser
    {
        private readonly static Regex damageRegex = new Regex(@"^\[(.+)\] ([a-zA-Z\s'`\-:]+?) (hit|hits|bash|bashes|backstab|backstabs|bite|bites|claw|claws|crush|crushes|frenzy|frenzies|gore|gores|hit|hits|kick|kicks|learn|learns|maul|mauls|punch|punches|pierce|pierces|rend|rends|shoot|shoots|slash|slashes|slam|slams|slice|slices|smash|smashes|sting|stings|strike|strikes|sweep|sweeps) (.+?) for (\d+) points of( .+? damage)?( by )?(.+)?\.( \([a-zA-Z\s]+?\))?$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return damageRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {

            var pa = new PlayerAction(ParseMatchTypes.Hit);
            var match = damageRegex.Match(input);

            pa.EventOccuredAt = ParseDate(match);
            pa.ActingActor = match.Groups[2].Captures[0].Value;
            pa.Action = match.Groups[3].Captures[0].Value;
            pa.TargetActor = match.Groups[4].Captures[0].Value;
            if (match.Groups[6].Success)
                pa.Type = match.Groups[6].Captures[0].Value.Trim();
            else
                pa.Type = "damage";
            pa.Amount = int.Parse(match.Groups[5].Captures[0].Value);
            if (match.Groups[8].Success)
                pa.Skill = match.Groups[8].Captures[0].Value.Trim();
            if (match.Groups[9].Success)
                pa.Extra = match.Groups[9].Captures[0].Value.Trim();
            return pa;
        }
    }
}