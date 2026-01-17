
The user has files on the ./spec/stage which need to be taken care of. Go through each file one by one, they may be different. If the file you find on the stage does not start with a `$ flag, then carry out the DEFAULT BEHAVIOUR as listed below. However, if a file DOES have a flag, please use the chart below to determine which mode of action to carry out. For example, if you find a file on the stage which starts with $prompt then you will search the table below for the $prompt section and implement the logic in that block alone. If you find a flag at the top of a file, DO NOT EXECUTE THE DEFAULT BEHAVIOR. JUST DELETE THE FILE INSTEAD DO NOT SORT IT.

$prompt:
Take the contents of the file and do exactly what it says. Now, DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.

$spellcheck:
Look at all the files in ./spec/sorted and please make sure they have proper spelling. Do not mess with things that seem to be spelled incorrectly on purpose for demonstration purpose and for the love of god please do not mess with any coding syntax or stuff like that. DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.

$sort:
Please review all the files in ./spec/sorted and make sure the directories within are named appropriately for the content they represent. Go through all the files names and make sure they are good too. Reorganize and make sure this structure within best represents the content within. DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.


$align:
Okay i need to go through all these files in ./spec/sorted and give them a top section like so:

```md
---
implemented: false
summary: "some summary of the file"
---
```

If a file already has an implementation and summary, leave it alone. However, you need to make sure the summary still lines up. If it doesn't change it. DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.


DEFAULT BEHAVIOUR:
If you find one file in ./spec/stage without a $ flag, then you need also handle ALL of the other files without a flag in a single go. We should not make multiple rounds to mangage these. Do them all in one go. BUT, leave files WITH $ flags alone. They will be handled later. ONLY touch files without flags in this case.

Our goal is to move the files from ./spec/stage into ./spec/sorted. The files in ./spec/sorted are sorted based on their content. We want to make use of subdirectories and file names to clearly outline the structure of the ./spec/sorted dir at an eye's glance.

Please review the content of the files in ./spec/stage and ./spec/sorted then migrate the files from ./spec/stage into ./spec/sorted. Give the files descriptive names and place them with other artifacts which have similar or related content.

When you migrate the files over, we should have a top section for each file like so:

```md
---
implemented: false
summary: "this file talks about nice colors"
---
nice colors are cool
```

This enables us to keep track if certain components of the system have been implemented or not. This also gives us a way to see which files are new as all the new commands will implemented: false up front.

This gives all files in ./spec/sorted a summary and a tracker as to if it has been implemented or not.

If the new insertions create a need to restructure the entire ./spec/sorted directory, then please do so. Our goal is to ensure this directory has all the artifacts sorted by content. Before you completed execution, make sure the stage directory is empty, we may have added new files.

If the staging dir is empty we are done. If we find the staging directory is completely empty halt execution no need to do anything


$implement:
Go through the ./spec/sorted directory and see all the features which have not been implemented. Then, after learning what needs to be implmented, make sure you understand how the whole system works by reading the spec at ./spec/sorted and then also the code in this project that is implmenting the spec. After doing all that, please intergrate our new unimplemented specifications into our project. DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.

$backwash:
Please read the code in this project to get an understanding of how it works and what it does. Then, after reviewing the code, see the spec implmeneted at ./spec/sorted and make sure the spec accurately reflects the software. If it does not, please overhaul the entire ./spec/sorted directory to make it accurately represent the project at hand. Then, mark all the files as implemented and make sure they have a good summary in a --- --- at the top YAML style. DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.
