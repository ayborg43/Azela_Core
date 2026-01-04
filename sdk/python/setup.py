"""
Setup file for GoSupabase Python SDK
"""

from setuptools import setup, find_packages

with open("README.md", "r", encoding="utf-8") as fh:
    long_description = fh.read()

with open("requirements.txt", "r", encoding="utf-8") as fh:
    requirements = [line.strip() for line in fh if line.strip() and not line.startswith("#")]

setup(
    name="gospabase",
    version="1.0.0",
    author="GoSupabase Team",
    author_email="team@gospabase.org",
    description="Python SDK for GoSupabase - a Supabase alternative built with Go",
    long_description=long_description,
    long_description_content_type="text/markdown",
    url="https://github.com/gospabase/gospabase",
    packages=find_packages(),
    classifiers=[
        "Development Status :: 4 - Beta",
        "Intended Audience :: Developers",
        "License :: OSI Approved :: MIT License",
        "Operating System :: OS Independent",
        "Programming Language :: Python :: 3",
        "Programming Language :: Python :: 3.7",
        "Programming Language :: Python :: 3.8",
        "Programming Language :: Python :: 3.9",
        "Programming Language :: Python :: 3.10",
        "Programming Language :: Python :: 3.11",
    ],
    python_requires=">=3.7",
    install_requires=requirements,
    keywords="gospabase, supabase, database, authentication, storage, realtime, functions",
)