using System;
using System.Collections.Generic;
using System.IO;
using System.Text.RegularExpressions;
using System.Threading.Tasks;
using Model;

namespace ParseService.Services.RaidServices
{
    public class RaidRoosterService //: ParserBase
    {
        private string eqRootPath;
        private static string pattern = "Outputfile Complete: (.*)";

        public RaidRoosterService(string eqRootPath)
        {
            this.eqRootPath = eqRootPath;
        }

        public async Task Parse(IEnumerable<string> lines)
        {
            foreach (var line in lines)
            {
                var matches = RegexpMatches(pattern, line);
                if (matches.Count > 0)
                {
                    var rooster = ParseRaidRoster(matches);
                    // StateService.PushRaidRoster(rooster);
                }
            }
        }

        private RaidRooster ParseRaidRoster(List<string> result)
        {
            var parsedRaidRoosterFileName = result[1];
            var roosterPath = Path.Combine(eqRootPath, parsedRaidRoosterFileName);
            // Console.WriteLine(roosterPath);
            RaidRooster rooster = FromFile(roosterPath);
            return rooster;
        }

        private static RaidRooster FromFile(string roosterFilePath)
        {
            var rooster = new RaidRooster();
            rooster.RaidRoosterFile = roosterFilePath;
            var lines = File.ReadAllLines(roosterFilePath);
            foreach (var line in lines)
            {
                var player = Player.Parse(line);
                rooster.AttendingMembers.Add(player);
                Console.WriteLine(player.Name);
            }
            return rooster;
        }
        protected List<string> RegexpMatches(string pattern, string line)
        {
            var captures = new List<string>();
            if (Regex.IsMatch(line, pattern))
            {
                var match = Regex.Match(line, pattern);

                foreach (Group g in match.Groups)
                {
                    foreach (var c in g.Captures)
                    {
                        captures.Add(c.ToString());
                    }
                }
            }
            return captures;
        }
    }

}