using System.Collections.Generic;
using System.ComponentModel.DataAnnotations;
using System.IO;

namespace App.CommandLineModels;

// Input model definition
public class CommandLineModel
{
    [Display(Name = "WName of player who was taking the log")]
    [Required]
    public string PlayerName { get; set; }

    [Display(Name = "Name of server where log was gathered from")]
    [Required]
    public string ServerName { get; set; }


    [Display(Name = "The root directory of Everquest")]
    [Required]
    public string EqRootDirectory { get; set; }



    [Display(Name = "Number of seconds before reappearing target should be considered new combat")]
    [Required]
    public int CombatTimeoutSeconds { get; set; }


    [Display(Name = "Size of batch to process")]
    [Required]
    public int BatchSize { get; set; }
    public string LogFilePath
        {
            get
            {
                return Path.Combine(EqRootDirectory, "Logs", LogFileName);
            }
        }
        public string LogFileName
        {
            get
            {
                return
                    $"eqlog_{PlayerName}_{ServerName}.txt";
            }
        }
}