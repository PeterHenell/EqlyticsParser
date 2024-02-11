using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class DamageParser : LogParserBase
    {
        private readonly static Regex damageRegex = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'actor'[a-zA-Z\s'`\-:]+?) (?'action'hit|hits|bash|bashes|backstab|backstabs|bite|bites|claw|claws|crush|crushes|frenzy|frenzies|gore|gores|hit|hits|kick|kicks|learn|learns|maul|mauls|punch|punches|pierce|pierces|rend|rends|shoot|shoots|slash|slashes|slam|slams|slice|slices|smash|smashes|sting|stings|strike|strikes|sweep|sweeps) (?'target'.+?) for (?'amount'\d+) points of(?'type' .+? damage)?( by )?(?'skill'.+)?\.(?'extra' \([a-zA-Z\s]+?\))?$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));


        public override bool CanParse(string input)
        {
            return damageRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var match = damageRegex.Match(input);
            var pa = Match(match, ParseMatchTypes.Hit);
 
            if (pa.Type is null)
                pa.Type = "damage";
            if (pa.Action == "frenzy" || pa.Action == "frenzies")
            {
                pa.TargetActor = pa.TargetActor.Replace("on ", "");
            }

            return pa;
        }
    }
}